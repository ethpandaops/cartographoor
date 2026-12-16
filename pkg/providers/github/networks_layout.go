package github

import (
	"context"
	"fmt"
	"maps"
	"path"
	"slices"

	gh "github.com/google/go-github/v53/github"
	"github.com/sirupsen/logrus"
	"gopkg.in/yaml.v3"

	"github.com/ethpandaops/cartographoor/pkg/discovery"
)

const (
	networkSpecFile   = "network.yaml"
	defaultImagesPath = "defaults/images.yaml"
)

// networkSpec holds the network.yaml fields discovery reads.
type networkSpec struct {
	Name   string            `yaml:"name"`
	Images map[string]string `yaml:"images"`
}

// discoverNetworksLayout discovers networks in a repository with the networks layout, where each network lives in
// networks/<family>/<short>/ and its network.yaml gives its full name.
func (p *Provider) discoverNetworksLayout(
	ctx context.Context,
	client *gh.Client,
	repoPath, owner, repo string,
) (map[string]discovery.Network, error) {
	_, families, _, err := client.Repositories.GetContents(ctx, owner, repo, discovery.RepositoryLayoutNetworks, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to get contents of %s directory: %w", discovery.RepositoryLayoutNetworks, err)
	}

	// Every network starts from the repository's default images, and its network.yaml overrides some of them.
	var defaultImages string

	defaultImagesFile, _, _, err := client.Repositories.GetContents(ctx, owner, repo, defaultImagesPath, nil)
	if err == nil {
		defaultImages, err = defaultImagesFile.GetContent()
	}

	if err != nil {
		p.log.WithError(err).WithField("repository", repoPath).Warn("Failed to read default images")
	}

	networks := make(map[string]discovery.Network)

	for _, family := range families {
		if family.GetType() != "dir" {
			continue
		}

		familyPath := path.Join(discovery.RepositoryLayoutNetworks, family.GetName())

		_, dirs, _, err := client.Repositories.GetContents(ctx, owner, repo, familyPath, nil)
		if err != nil {
			p.log.WithError(err).WithField("path", familyPath).Error("Failed to list networks of family")

			continue
		}

		for _, dir := range dirs {
			if dir.GetType() != "dir" {
				continue
			}

			networkPath := path.Join(familyPath, dir.GetName())

			networkConfig, err := p.networksLayoutConfig(ctx, client, repoPath, owner, repo, networkPath, dir, defaultImages)
			if err != nil {
				p.log.WithError(err).WithField("path", networkPath).Error("Failed to read network")

				continue
			}

			networks[networkConfig.PrefixedName] = p.createNetwork(ctx, networkConfig)
		}
	}

	return networks, nil
}

// networksLayoutConfig reads one network of a repository with the networks layout.
func (p *Provider) networksLayoutConfig(
	ctx context.Context,
	client *gh.Client,
	repoPath, owner, repo, networkPath string,
	dir *gh.RepositoryContent,
	defaultImages string,
) (*NetworkConfig, error) {
	specFile, _, _, err := client.Repositories.GetContents(ctx, owner, repo, path.Join(networkPath, networkSpecFile), nil)
	if err != nil {
		return nil, fmt.Errorf("failed to get %s: %w", networkSpecFile, err)
	}

	content, err := specFile.GetContent()
	if err != nil {
		return nil, fmt.Errorf("failed to decode %s: %w", networkSpecFile, err)
	}

	var spec networkSpec
	if err = yaml.Unmarshal([]byte(content), &spec); err != nil {
		return nil, fmt.Errorf("failed to parse %s: %w", networkSpecFile, err)
	}

	if spec.Name == "" {
		return nil, fmt.Errorf("%s has no name", networkSpecFile)
	}

	networkConfig := &NetworkConfig{
		Name:         dir.GetName(),
		PrefixedName: spec.Name,
		Repository:   repoPath,
		Owner:        owner,
		Repo:         repo,
		Path:         networkPath,
		URL:          dir.GetHTMLURL(),
		Status:       inactive,
		// Every network in this layout runs a DNS server on its bootnodes for srv.<network>.
		SelfHostedDNS:  true,
		ConfigYAMLPath: path.Join(networkPath, "config", "network-config", "config.yaml"),
		DevnetSpec:     dir.GetHTMLURL() + "/config/network-config",
	}

	networkConfig.HiveURL, err = p.checkHiveAvailability(ctx, spec.Name)
	if err != nil {
		p.log.WithField("network", spec.Name).Debug("hive is not available for network")
	}

	// devnetctl render writes kubernetes/config/ for every network ArgoCD deploys. Its values.yaml holds the domain
	// and the files the network's config site serves.
	networkConfig.ConfigFiles, networkConfig.Domain = p.getNetworkConfigs(
		ctx, client, owner, repo, path.Join(networkPath, kubernetesDir), spec.Name,
	)
	if networkConfig.Domain == "" {
		return networkConfig, nil
	}

	networkConfig.Status = active
	networkConfig.ConfigYAMLURL = fmt.Sprintf("https://config.%s/metadata/config.yaml", networkConfig.Domain)
	networkConfig.Images.URL = specFile.GetHTMLURL()
	networkConfig.Images.Clients, networkConfig.Images.Tools = p.networkImages(defaultImages, spec.Images, spec.Name)

	p.log.WithFields(logrus.Fields{
		"network": spec.Name,
		"domain":  networkConfig.Domain,
	}).Debug("Discovered active network")

	return networkConfig, nil
}

// networkImages applies a network.yaml's image overrides to the repository's default images.
func (p *Provider) networkImages(
	defaultImages string,
	overrides map[string]string,
	networkName string,
) ([]discovery.ClientImage, []discovery.ToolImage) {
	clients, tools := p.parseImagesYaml(defaultImages, networkName)
	applied := make(map[string]bool, len(overrides))

	for i := range clients {
		if image, ok := overrides[clients[i].Name]; ok {
			clients[i].Version = imageVersion(image)
			applied[clients[i].Name] = true
		}
	}

	for i := range tools {
		if image, ok := overrides[tools[i].Name]; ok {
			tools[i].Version = imageVersion(image)
			applied[tools[i].Name] = true
		}
	}

	for _, name := range slices.Sorted(maps.Keys(overrides)) {
		if applied[name] {
			continue
		}

		if discovery.IsKnownClient(name) {
			clients = append(clients, discovery.ClientImage{Name: name, Version: imageVersion(overrides[name])})
		} else {
			tools = append(tools, discovery.ToolImage{Name: name, Version: imageVersion(overrides[name])})
		}
	}

	return clients, tools
}
