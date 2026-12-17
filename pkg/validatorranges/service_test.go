package validatorranges

import (
	"testing"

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

func TestHasRepositoryInventory(t *testing.T) {
	tests := []struct {
		name    string
		network discovery.Network
		want    bool
	}{
		{name: "static network", network: discovery.Network{Name: "hoodi"}, want: true},
		{
			name:    "template-devnets network",
			network: discovery.Network{Repository: "ethpandaops/fusaka-devnets", Path: "network-configs/devnet-5"},
			want:    true,
		},
		{
			name:    "ethereum-devnets network",
			network: discovery.Network{Repository: "ethpandaops/ethereum-devnets", Path: "networks/orb/devnet-0"},
			want:    false,
		},
		{
			name:    "archived ethereum-devnets network",
			network: discovery.Network{Repository: "ethpandaops/ethereum-devnets", Path: "networks-archive/pilot/devnet-0"},
			want:    false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := hasRepositoryInventory(tt.network); got != tt.want {
				t.Errorf("hasRepositoryInventory(%+v) = %v, want %v", tt.network, got, tt.want)
			}
		})
	}
}
