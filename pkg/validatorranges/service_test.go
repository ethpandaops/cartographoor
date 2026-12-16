package validatorranges

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ethpandaops/cartographoor/pkg/discovery"
)

func TestInventoryDirName(t *testing.T) {
	tests := []struct {
		network string
		repo    string
		want    string
	}{
		{network: "fusaka-devnet-5", repo: "ethpandaops/fusaka-devnets", want: "devnet-5"},
		{network: "glamsterdam-devnet-8", repo: "ethpandaops/glamsterdam-devnets", want: "devnet-8"},
		{network: "glamsterdam-msf-1", repo: "ethpandaops/glamsterdam-devnets", want: "msf-1"},
		{network: "heze-devnet-1", repo: "ethpandaops/heze-devnets", want: "devnet-1"},
		{network: "mainnet", repo: "ethpandaops/ansible", want: "mainnet"},
		{network: "hoodi", repo: "", want: "hoodi"},
		{network: "other-devnet-0", repo: "ethpandaops/glamsterdam-devnets", want: "other-devnet-0"},
		{network: "devnet-3", repo: "ethpandaops/devnets", want: "devnet-3"},
	}

	for _, tt := range tests {
		t.Run(tt.network, func(t *testing.T) {
			if got := inventoryDirName(tt.network, tt.repo); got != tt.want {
				t.Errorf("inventoryDirName(%q, %q) = %q, want %q", tt.network, tt.repo, got, tt.want)
			}
		})
	}
}

func TestBuildNetworkRanges_InventorySources(t *testing.T) {
	const configURL = "https://config.pilot-devnet-0.ethpandaops.io/api/v1/nodes/validator-ranges"

	tests := []struct {
		name         string
		networkName  string
		network      discovery.Network
		wantRequests []string
	}{
		{
			name:         "networks layout reads only the config service",
			networkName:  "pilot-devnet-0",
			network:      discovery.Network{Repository: "ethpandaops/ethereum-devnets", Path: "networks/pilot/devnet-0"},
			wantRequests: []string{configURL},
		},
		{
			name:        "network-configs layout also reads the ansible inventory",
			networkName: "fusaka-devnet-5",
			network:     discovery.Network{Repository: "ethpandaops/fusaka-devnets", Path: "network-configs/devnet-5"},
			wantRequests: []string{
				"https://raw.githubusercontent.com/ethpandaops/fusaka-devnets/master/ansible/inventories/devnet-5/inventory.ini",
				"https://raw.githubusercontent.com/ethpandaops/fusaka-devnets/master/ansible/inventories/devnet-5/hetzner_inventory.ini",
				configURL,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var requests []string

			s := &Service{
				fetcher: &Fetcher{httpClient: &http.Client{Transport: roundTripFunc(func(r *http.Request) *http.Response {
					requests = append(requests, r.URL.String())

					status, body := http.StatusNotFound, ""
					if r.URL.String() == configURL {
						status, body = http.StatusOK, `{"ranges": {"0-249": "lighthouse-geth-1", "250-499": "lighthouse-geth-2"}}`
					}

					return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body)), Request: r}
				})}},
				logger: logrus.New().WithField("test", t.Name()),
			}

			tt.network.GenesisConfig = &discovery.GenesisConfig{
				API: []discovery.ConfigFile{{Path: configRangesPath, URL: configURL}},
			}

			ranges := s.buildNetworkRanges(context.Background(), tt.networkName, tt.network)

			assert.Equal(t, tt.wantRequests, requests)
			require.NotNil(t, ranges)
			assert.Equal(t, 500, ranges.Validators.TotalCount)
			assert.Equal(t, []*ValidatorRange{{Start: 0, End: 250}}, ranges.Nodes["lighthouse-geth-1"].ValidatorRanges)
		})
	}
}

type roundTripFunc func(*http.Request) *http.Response

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r), nil
}
