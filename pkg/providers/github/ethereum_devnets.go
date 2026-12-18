package github

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"path"
	"slices"

	"github.com/ethpandaops/cartographoor/pkg/discovery"
	gh "github.com/google/go-github/v53/github"
	"github.com/sirupsen/logrus"
	"gopkg.in/yaml.v3"
)

const (
	ethereumDevnetsNetworksDir       = "networks"
	ethereumDevnetsArchiveDir        = "networks-archive"
	ethereumDevnetsDefaultImagesPath = "defaults/images.yaml"
	ethereumDevnetsSpecFile          = "network.yaml"
)

// ethereumDevnetsSpec is the part of a network's network.yaml that discovery reads.
type ethereumDevnetsSpec struct {
	Bootnodes struct {
		Count int `yaml:"count"`
	} `yaml:"bootnodes"`
	Images map[string]string `yaml:"images"`
}

// ethereumDevnetsNetwork is a network directory found in an ethereum-devnets layout repository.
type ethereumDevnetsNetwork struct {
	name   string
	path   string
	url    string
	status string
}

// discoverEthereumDevnetsNetworks discovers networks in a repository laid out like ethpandaops/ethereum-devnets.
func (p *Provider) discoverEthereumDevnetsNetworks(
	ctx context.Context,
	githubClient *gh.Client,
	repoPath, namePrefix, owner, repo string,
	excludeFamilies []string,
) (map[string]discovery.Network, error) {
	live, err := p.listEthereumDevnetsNetworks(
		ctx, githubClient, owner, repo, ethereumDevnetsNetworksDir, active, excludeFamilies,
	)
	if err != nil {
		return nil, err
	}

	archived, err := p.listEthereumDevnetsNetworks(
		ctx, githubClient, owner, repo, ethereumDevnetsArchiveDir, inactive, excludeFamilies,
	)
	if err != nil && !isNotFound(err) {
		return nil, err
	}

	defaultClients, defaultTools := p.getEthereumDevnetsDefaultImages(ctx, githubClient, owner, repo)

	networks := make(map[string]discovery.Network, len(live)+len(archived))

	// Live networks come last so they win over an archived network of the same name.
	for _, found := range append(archived, live...) {
		networkConfig := &NetworkConfig{
			Name:           found.name,
			PrefixedName:   namePrefix + found.name,
			Repository:     repoPath,
			Owner:          owner,
			Repo:           repo,
			Path:           found.path,
			URL:            found.url,
			Layout:         LayoutEthereumDevnets,
			ConfigYAMLPath: path.Join(found.path, "config", "network-config", "config.yaml"),
			Status:         found.status,
		}

		log := p.log.WithFields(logrus.Fields{
			"repo":    repoPath,
			"network": found.name,
		})

		spec, specErr := p.getEthereumDevnetsSpec(ctx, githubClient, owner, repo, found.path)
		if specErr != nil {
			log.WithError(specErr).Warn("Failed to read network.yaml")
		} else {
			// Every bootnode runs the network's DNS server.
			networkConfig.SelfHostedDNS = spec.Bootnodes.Count > 0
		}

		if found.status == active {
			networkConfig.ConfigFiles, networkConfig.Domain = p.getNetworkConfigs(
				ctx, githubClient, owner, repo, path.Join(found.path, kubernetesDir), found.name,
			)

			if spec != nil {
				networkConfig.Images.URL = fmt.Sprintf(
					"https://github.com/%s/%s/blob/master/%s", owner, repo, path.Join(found.path, ethereumDevnetsSpecFile),
				)
				networkConfig.Images.Clients, networkConfig.Images.Tools = mergeImages(defaultClients, defaultTools, spec.Images)
			}
		}

		hiveURL, hiveErr := p.checkHiveAvailability(ctx, found.name)
		if hiveErr != nil {
			log.Debug("hive is not available for network")
		}

		networkConfig.HiveURL = hiveURL

		networks[networkConfig.PrefixedName] = p.createNetwork(ctx, networkConfig)
	}

	return networks, nil
}

// listEthereumDevnetsNetworks lists the networks under baseDir/<family>/<name>, named <family>-<name>,
// skipping the families in excludeFamilies.
func (p *Provider) listEthereumDevnetsNetworks(
	ctx context.Context,
	githubClient *gh.Client,
	owner, repo, baseDir, status string,
	excludeFamilies []string,
) ([]ethereumDevnetsNetwork, error) {
	_, families, _, err := githubClient.Repositories.GetContents(ctx, owner, repo, baseDir, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to get contents of %s directory: %w", baseDir, err)
	}

	var networks []ethereumDevnetsNetwork

	for _, family := range families {
		if family.GetType() != "dir" || slices.Contains(excludeFamilies, family.GetName()) {
			continue
		}

		familyPath := path.Join(baseDir, family.GetName())

		_, dirs, _, familyErr := githubClient.Repositories.GetContents(ctx, owner, repo, familyPath, nil)
		if familyErr != nil {
			return nil, fmt.Errorf("failed to get contents of %s directory: %w", familyPath, familyErr)
		}

		for _, dir := range dirs {
			if dir.GetType() != "dir" {
				continue
			}

			networks = append(networks, ethereumDevnetsNetwork{
				name:   family.GetName() + "-" + dir.GetName(),
				path:   path.Join(familyPath, dir.GetName()),
				url:    dir.GetHTMLURL(),
				status: status,
			})
		}
	}

	return networks, nil
}

// getEthereumDevnetsSpec reads the network.yaml in a network directory.
func (p *Provider) getEthereumDevnetsSpec(
	ctx context.Context,
	githubClient *gh.Client,
	owner, repo, networkPath string,
) (*ethereumDevnetsSpec, error) {
	content, err := getFileContent(ctx, githubClient, owner, repo, path.Join(networkPath, ethereumDevnetsSpecFile))
	if err != nil {
		return nil, err
	}

	var spec ethereumDevnetsSpec
	if err = yaml.Unmarshal([]byte(content), &spec); err != nil {
		return nil, fmt.Errorf("failed to parse %s: %w", ethereumDevnetsSpecFile, err)
	}

	return &spec, nil
}

// getEthereumDevnetsDefaultImages reads the repository's default images, which every network.yaml overrides.
func (p *Provider) getEthereumDevnetsDefaultImages(
	ctx context.Context,
	githubClient *gh.Client,
	owner, repo string,
) ([]discovery.ClientImage, []discovery.ToolImage) {
	content, err := getFileContent(ctx, githubClient, owner, repo, ethereumDevnetsDefaultImagesPath)
	if err != nil {
		p.log.WithError(err).WithField("repo", owner+"/"+repo).Warn("Failed to read default images")

		return nil, nil
	}

	return p.parseImagesYaml(content, ethereumDevnetsDefaultImagesPath)
}

// mergeImages applies a network's image overrides to the default images. An override with no default is a tool.
func mergeImages(
	defaultClients []discovery.ClientImage,
	defaultTools []discovery.ToolImage,
	overrides map[string]string,
) ([]discovery.ClientImage, []discovery.ToolImage) {
	var (
		clients = slices.Clone(defaultClients)
		tools   = slices.Clone(defaultTools)
		unused  = maps.Clone(overrides)
	)

	for i := range clients {
		if image, ok := overrides[clients[i].Name]; ok {
			clients[i].Version = imageVersion(image)

			delete(unused, clients[i].Name)
		}
	}

	for i := range tools {
		if image, ok := overrides[tools[i].Name]; ok {
			tools[i].Version = imageVersion(image)

			delete(unused, tools[i].Name)
		}
	}

	for _, name := range slices.Sorted(maps.Keys(unused)) {
		tools = append(tools, discovery.ToolImage{Name: name, Version: imageVersion(unused[name])})
	}

	return clients, tools
}

// getFileContent returns the decoded content of a file in a repository.
func getFileContent(ctx context.Context, githubClient *gh.Client, owner, repo, filePath string) (string, error) {
	fileContent, _, _, err := githubClient.Repositories.GetContents(ctx, owner, repo, filePath, nil)
	if err != nil {
		return "", fmt.Errorf("failed to get %s: %w", filePath, err)
	}

	if fileContent == nil {
		return "", fmt.Errorf("%s is not a file", filePath)
	}

	content, err := fileContent.GetContent()
	if err != nil {
		return "", fmt.Errorf("failed to decode %s: %w", filePath, err)
	}

	return content, nil
}

// isNotFound reports whether a GitHub API error is a 404.
func isNotFound(err error) bool {
	var ghErr *gh.ErrorResponse

	return errors.As(err, &ghErr) && ghErr.Response != nil && ghErr.Response.StatusCode == http.StatusNotFound
}
