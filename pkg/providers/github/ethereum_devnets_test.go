package github

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/ethpandaops/cartographoor/pkg/discovery"
	gh "github.com/google/go-github/v53/github"
	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestProvider_DiscoverEthereumDevnetsLayout(t *testing.T) {
	testCases := []struct {
		name           string
		withArchive    bool
		expectedStatus map[string]string
	}{
		{
			name:        "live and archived networks",
			withArchive: true,
			expectedStatus: map[string]string{
				"orb-devnet-0":   "active",
				"pilot-devnet-3": "active",
				"pilot-devnet-0": "inactive",
			},
		},
		{
			name:        "no networks-archive directory",
			withArchive: false,
			expectedStatus: map[string]string{
				"orb-devnet-0":   "active",
				"pilot-devnet-3": "active",
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			networks, err := discoverEthereumDevnets(t, mockEthereumDevnetsAPI(t, tc.withArchive), discovery.GitHubRepositoryConfig{
				Name:   "ethpandaops/ethereum-devnets",
				Layout: LayoutEthereumDevnets,
			})
			require.NoError(t, err)

			statuses := make(map[string]string, len(networks))
			for key, network := range networks {
				statuses[key] = network.Status

				assert.Equal(t, key, network.Name)
				assert.Equal(t, "ethpandaops/ethereum-devnets", network.Repository)
			}

			assert.Equal(t, tc.expectedStatus, statuses)

			orb := networks["orb-devnet-0"]
			assert.Equal(t, "networks/orb/devnet-0", orb.Path)
			assert.Equal(t, "https://github.com/ethpandaops/ethereum-devnets/tree/master/networks/orb/devnet-0", orb.URL)
			assert.True(t, orb.SelfHostedDNS)
			assert.Equal(t, uint64(708091751), orb.ChainID)

			require.NotNil(t, orb.GenesisConfig)
			assert.Equal(t, uint64(1797465828), orb.GenesisConfig.GenesisTime)
			assert.Equal(t, uint64(60), orb.GenesisConfig.GenesisDelay)
			assert.Equal(t, []discovery.ConfigFile{
				{Path: "/metadata/config.yaml", URL: "https://config.orb-devnet-0.ethpandaops.invalid/metadata/config.yaml"},
			}, orb.GenesisConfig.Metadata)
			assert.Equal(t, []discovery.ConfigFile{
				{Path: "/api/v1/nodes/validator-ranges", URL: "https://config.orb-devnet-0.ethpandaops.invalid/api/v1/nodes/validator-ranges"},
			}, orb.GenesisConfig.API)

			require.NotNil(t, orb.Forks)
			assert.Equal(t, uint64(0), orb.Forks.Consensus["electra"].Epoch)

			require.NotNil(t, orb.ServiceURLs)
			assert.Empty(t, orb.ServiceURLs.DevnetSpec)

			require.NotNil(t, orb.Images)
			assert.Equal(t, "https://github.com/ethpandaops/ethereum-devnets/blob/master/networks/orb/devnet-0/network.yaml", orb.Images.URL)
			assert.Equal(t, []discovery.ClientImage{
				{Name: "lighthouse", Version: "orb-devnet-0"},
				{Name: "nimbus", Version: "multiarch-latest"},
				{Name: "geth", Version: "hegota-devnet-0"},
			}, orb.Images.Clients)
			assert.Equal(t, []discovery.ToolImage{
				{Name: "xatu_sentry", Version: "orb-devnet-0-debian"},
				{Name: "dora", Version: "master-latest"},
			}, orb.Images.Tools)

			if tc.withArchive {
				retired := networks["pilot-devnet-0"]
				assert.Equal(t, "networks-archive/pilot/devnet-0", retired.Path)
				assert.True(t, retired.SelfHostedDNS)
				assert.Nil(t, retired.GenesisConfig)
				assert.Nil(t, retired.Images)
			}
		})
	}
}

func TestProvider_DiscoverEthereumDevnetsLayoutWithPrefix(t *testing.T) {
	networks, err := discoverEthereumDevnets(t, mockEthereumDevnetsAPI(t, false), discovery.GitHubRepositoryConfig{
		Name:       "ethpandaops/ethereum-devnets",
		NamePrefix: "eth-",
		Layout:     LayoutEthereumDevnets,
	})
	require.NoError(t, err)

	require.Contains(t, networks, "eth-orb-devnet-0")
	assert.Equal(t, "orb-devnet-0", networks["eth-orb-devnet-0"].Name)
}

func TestProvider_DiscoverEthereumDevnetsLayoutExcludeFamilies(t *testing.T) {
	networks, err := discoverEthereumDevnets(t, mockEthereumDevnetsAPI(t, true), discovery.GitHubRepositoryConfig{
		Name:            "ethpandaops/ethereum-devnets",
		Layout:          LayoutEthereumDevnets,
		ExcludeFamilies: []string{"pilot"},
	})
	require.NoError(t, err)

	// Both the live pilot-devnet-3 and the archived pilot-devnet-0 are dropped.
	assert.Equal(t, []string{"orb-devnet-0"}, slices.Collect(maps.Keys(networks)))
	assert.Equal(t, "active", networks["orb-devnet-0"].Status)
}

func TestProvider_DiscoverUnknownLayout(t *testing.T) {
	_, err := discoverEthereumDevnets(t, mockEthereumDevnetsAPI(t, false), discovery.GitHubRepositoryConfig{
		Name:   "ethpandaops/ethereum-devnets",
		Layout: "flat",
	})
	require.ErrorContains(t, err, `unknown repository layout "flat"`)
}

func TestProvider_DiscoverEthereumDevnetsLayoutMissingNetworks(t *testing.T) {
	_, err := discoverEthereumDevnets(t, httptest.NewServer(http.NotFoundHandler()), discovery.GitHubRepositoryConfig{
		Name:   "ethpandaops/ethereum-devnets",
		Layout: LayoutEthereumDevnets,
	})
	require.ErrorContains(t, err, "networks directory")
}

func TestMergeImages(t *testing.T) {
	defaultClients := []discovery.ClientImage{{Name: "lighthouse", Version: "latest"}, {Name: "geth", Version: "stable"}}
	defaultTools := []discovery.ToolImage{{Name: "dora", Version: "master-latest"}}

	tests := []struct {
		name            string
		overrides       map[string]string
		expectedClients []discovery.ClientImage
		expectedTools   []discovery.ToolImage
	}{
		{
			name:            "no overrides",
			expectedClients: defaultClients,
			expectedTools:   defaultTools,
		},
		{
			name:            "client and tool overrides",
			overrides:       map[string]string{"geth": "ethpandaops/geth:orb-devnet-0", "dora": "ethpandaops/dora:v1"},
			expectedClients: []discovery.ClientImage{{Name: "lighthouse", Version: "latest"}, {Name: "geth", Version: "orb-devnet-0"}},
			expectedTools:   []discovery.ToolImage{{Name: "dora", Version: "v1"}},
		},
		{
			name:            "overrides without a default are tools",
			overrides:       map[string]string{"zeta": "zeta:1", "alpha": "alpha:2"},
			expectedClients: defaultClients,
			expectedTools: []discovery.ToolImage{
				{Name: "dora", Version: "master-latest"}, {Name: "alpha", Version: "2"}, {Name: "zeta", Version: "1"},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			clients, tools := mergeImages(defaultClients, defaultTools, tt.overrides)
			assert.Equal(t, tt.expectedClients, clients)
			assert.Equal(t, tt.expectedTools, tools)
		})
	}

	assert.Equal(t, "latest", defaultClients[0].Version, "defaults must not be modified")
}

// discoverEthereumDevnets runs discovery for one repository against a mock GitHub API, with hive unavailable.
func discoverEthereumDevnets(
	t *testing.T,
	server *httptest.Server,
	repoConfig discovery.GitHubRepositoryConfig,
) (map[string]discovery.Network, error) {
	t.Helper()
	t.Cleanup(server.Close)

	hiveClient := &http.Client{Transport: notFoundTransport{}}

	provider, err := NewProvider(logrus.New(), hiveClient)
	require.NoError(t, err)

	provider.githubClient = gh.NewClient(&http.Client{Transport: &mockTransport{URL: server.URL}})

	return provider.discoverRepositoryNetworks(context.Background(), provider.githubClient, repoConfig)
}

type notFoundTransport struct{}

func (notFoundTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	return &http.Response{
		StatusCode: http.StatusNotFound,
		Body:       io.NopCloser(strings.NewReader("")),
		Request:    req,
	}, nil
}

// mockEthereumDevnetsAPI serves an ethereum-devnets layout repository through the GitHub contents API.
func mockEthereumDevnetsAPI(t *testing.T, withArchive bool) *httptest.Server {
	t.Helper()

	const (
		repoURL  = "https://github.com/ethpandaops/ethereum-devnets"
		contents = "/ethpandaops/ethereum-devnets/contents/"
	)

	dirs := map[string][]string{
		"networks":       {"orb", "pilot"},
		"networks/orb":   {"devnet-0"},
		"networks/pilot": {"devnet-3"},
	}

	if withArchive {
		dirs["networks-archive"] = []string{"pilot"}
		dirs["networks-archive/pilot"] = []string{"devnet-0", "devnet-3"}
	}

	files := map[string]string{
		"defaults/images.yaml": `default_ethereum_client_images:
  lighthouse: sigp/lighthouse:latest
  nimbus: statusim/nimbus-eth2:multiarch-latest
  geth: ethereum/client-go:stable
default_tooling_images:
  xatu_sentry: ethpandaops/xatu:latest
  dora: ethpandaops/dora:master-latest
`,
		"networks/orb/devnet-0/network.yaml": `name: orb-devnet-0
bootnodes: {count: 2, regions: [ams3, nyc1]}
images:
  lighthouse: ethpandaops/lighthouse:orb-devnet-0
  geth: ethpandaops/geth:hegota-devnet-0
  xatu_sentry: ethpandaops/xatu:orb-devnet-0-debian
`,
		"networks/orb/devnet-0/kubernetes/config/values.yaml": `config:
    enabled: true
    files:
        - path: /metadata/config.yaml
          target: /orb-devnet-0/config/config.yaml
        - path: /api/v1/nodes/validator-ranges
          target: /orb-devnet-0/validator-ranges.json
domain: orb-devnet-0.ethpandaops.invalid
`,
		"networks/orb/devnet-0/config/network-config/config.yaml": `PRESET_BASE: mainnet
MIN_GENESIS_TIME: 1797465828
GENESIS_DELAY: 60
ELECTRA_FORK_EPOCH: 0
DEPOSIT_CHAIN_ID: 708091751
`,
		"networks/pilot/devnet-3/network.yaml":         "name: pilot-devnet-3\nbootnodes: {count: 2}\n",
		"networks-archive/pilot/devnet-0/network.yaml": "name: pilot-devnet-0\nbootnodes: {count: 2}\n",
		"networks-archive/pilot/devnet-3/network.yaml": "name: pilot-devnet-3\nbootnodes: {count: 2}\n",
	}

	mux := http.NewServeMux()
	mux.HandleFunc(contents, func(w http.ResponseWriter, r *http.Request) {
		repoPath := strings.TrimPrefix(r.URL.Path, contents)

		var body any

		if children, ok := dirs[repoPath]; ok {
			entries := make([]map[string]string, 0, len(children))
			for _, child := range children {
				entries = append(entries, map[string]string{
					"name":     child,
					"path":     repoPath + "/" + child,
					"type":     "dir",
					"html_url": repoURL + "/tree/master/" + repoPath + "/" + child,
				})
			}

			body = entries
		} else if content, ok := files[repoPath]; ok {
			body = map[string]string{
				"name":     repoPath[strings.LastIndex(repoPath, "/")+1:],
				"path":     repoPath,
				"type":     "file",
				"encoding": "base64",
				"content":  base64.StdEncoding.EncodeToString([]byte(content)),
			}
		} else {
			http.NotFound(w, r)

			return
		}

		w.Header().Set("Content-Type", "application/json")
		require.NoError(t, json.NewEncoder(w).Encode(body))
	})

	return httptest.NewServer(mux)
}
