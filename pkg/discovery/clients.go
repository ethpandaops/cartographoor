package discovery

import (
	"slices"
	"strings"
)

// Define a list of known clients.
const (
	CLLighthouse = "lighthouse"
	CLPrysm      = "prysm"
	CLLodestar   = "lodestar"
	CLNimbus     = "nimbus"
	CLTeku       = "teku"
	CLGrandine   = "grandine"
	CLEthlambda  = "ethlambda"
	ELNethermind = "nethermind"
	ELNimbusel   = "nimbusel"
	ELBesu       = "besu"
	ELGeth       = "geth"
	ELReth       = "reth"
	ELErigon     = "erigon"
	ELEthereumJS = "ethereumjs"
	ELEthrex     = "ethrex"
)

const (
	CLClientType = "consensus"
	ELClientType = "execution"
)

var (
	// Buckets of known clients.
	CLClients = []string{CLLighthouse, CLPrysm, CLLodestar, CLNimbus, CLTeku, CLGrandine, CLEthlambda}
	ELClients = []string{ELNethermind, ELNimbusel, ELBesu, ELGeth, ELReth, ELErigon, ELEthereumJS, ELEthrex}

	// DefaultDisplayNames maps clients to their default display names.
	DefaultDisplayNames = map[string]string{
		CLLighthouse: "Lighthouse",
		CLPrysm:      "Prysm",
		CLLodestar:   "Lodestar",
		CLNimbus:     "Nimbus",
		CLTeku:       "Teku",
		CLGrandine:   "Grandine",
		CLEthlambda:  "ethlambda",
		ELNethermind: "Nethermind",
		ELNimbusel:   "NimbusEL",
		ELBesu:       "Besu",
		ELGeth:       "Geth",
		ELReth:       "Reth",
		ELErigon:     "Erigon",
		ELEthereumJS: "EthereumJS",
		ELEthrex:     "Ethrex",
	}

	// DefaultRepositories maps clients to their default source repositories.
	DefaultRepositories = map[string]string{
		CLLighthouse: "sigp/lighthouse",
		CLPrysm:      "OffchainLabs/prysm",
		CLLodestar:   "chainsafe/lodestar",
		CLNimbus:     "status-im/nimbus-eth2",
		CLTeku:       "ConsenSys/teku",
		CLGrandine:   "grandinetech/grandine",
		CLEthlambda:  "lambdaclass/ethlambda",
		ELNethermind: "NethermindEth/nethermind",
		ELNimbusel:   "status-im/nimbus-eth1",
		ELBesu:       "hyperledger/besu",
		ELGeth:       "ethereum/go-ethereum",
		ELReth:       "paradigmxyz/reth",
		ELErigon:     "erigontech/erigon",
		ELEthereumJS: "ethereumjs/ethereumjs-monorepo",
		ELEthrex:     "lambdaclass/ethrex",
	}

	// DefaultBranches maps clients to their default branches.
	DefaultBranches = map[string]string{
		CLLighthouse: "stable",
		CLPrysm:      "develop",
		CLLodestar:   "unstable",
		CLNimbus:     "stable",
		CLTeku:       "master",
		CLGrandine:   "develop",
		CLEthlambda:  "main",
		ELNethermind: "master",
		ELNimbusel:   "master",
		ELBesu:       "main",
		ELGeth:       "master",
		ELReth:       "main",
		ELErigon:     "main",
		ELEthereumJS: "master",
		ELEthrex:     "main",
	}

	DefaultWebsiteURLs = map[string]string{
		CLLighthouse: "https://lighthouse.sigmaprime.io/",
		CLTeku:       "https://consensys.io/teku",
		CLPrysm:      "https://www.offchainlabs.com/prysm",
		CLLodestar:   "https://lodestar.chainsafe.io/",
		CLNimbus:     "https://nimbus.team/",
		CLGrandine:   "https://grandine.io/",
		CLEthlambda:  "https://ethlambda.xyz/",
		ELNethermind: "https://nethermind.io/",
		ELNimbusel:   "https://nimbus.team/",
		ELBesu:       "https://hyperledger.org/",
		ELGeth:       "https://geth.ethereum.org/",
		ELReth:       "https://www.paradigm.xyz/",
		ELErigon:     "https://erigon.tech/",
		ELEthereumJS: "https://ethereumjs.github.io/",
		ELEthrex:     "https://ethrex.xyz/",
	}

	DefaultDocsURLs = map[string]string{
		CLLighthouse: "https://lighthouse-book.sigmaprime.io/",
		CLTeku:       "https://docs.teku.consensys.io/",
		CLPrysm:      "https://www.offchainlabs.com/prysm/docs",
		CLLodestar:   "https://chainsafe.github.io/lodestar/",
		CLNimbus:     "https://nimbus.guide/index.html",
		CLGrandine:   "https://docs.grandine.io/",
		CLEthlambda:  "https://docs.ethlambda.xyz/",
		ELNethermind: "https://docs.nethermind.io/",
		ELNimbusel:   "https://nimbus.guide/index.html",
		ELBesu:       "https://besu.hyperledger.org/",
		ELGeth:       "https://geth.ethereum.org/docs",
		ELReth:       "https://reth.rs/",
		ELErigon:     "https://docs.erigon.tech/",
		ELEthereumJS: "https://ethereumjs.readthedocs.io/",
		ELEthrex:     "https://docs.ethrex.xyz/",
	}
)

// ExtractClientTypeFromVersion extracts and normalizes the client type from a version string.
// It handles version strings like "Geth/v1.16.2-unstable..." and returns "geth".
// Returns the normalized client type and whether it's a known valid client.
func ExtractClientTypeFromVersion(version string) (clientType string, isKnown bool) {
	if version == "" {
		return "", false
	}

	// Extract the client name from version string
	// Most clients use format: "ClientName/version-info"
	var rawClientName string

	if idx := strings.Index(version, "/"); idx > 0 {
		rawClientName = version[:idx]
	} else {
		// Some clients might not have a slash
		rawClientName = version
	}

	// Normalize the client name
	normalizedName := strings.ToLower(strings.TrimSpace(rawClientName))

	// Check if it's a known consensus client
	for _, known := range CLClients {
		if normalizedName == known {
			return known, true
		}
	}

	// Check if it's a known execution client
	for _, known := range ELClients {
		if normalizedName == known {
			return known, true
		}
	}

	// Handle special cases and aliases
	aliases := map[string]string{
		"go-ethereum":     ELGeth,
		"nimbus-eth1":     ELNimbusel,
		"nimbus-eth2":     CLNimbus,
		"prysm-beacon":    CLPrysm,
		"lighthouse-bn":   CLLighthouse,
		"teku-beacon":     CLTeku,
		"grandine-beacon": CLGrandine,
	}

	if mapped, ok := aliases[normalizedName]; ok {
		return mapped, true
	}

	// Return the normalized name even if not in our known list
	// This allows for new clients that might not be in our constants yet
	return normalizedName, false
}

// GetClientType returns the type (consensus/execution) for a given client name.
func GetClientType(clientName string) string {
	normalizedName := strings.ToLower(strings.TrimSpace(clientName))

	// Check consensus clients
	if slices.Contains(CLClients, normalizedName) {
		return CLClientType
	}

	// Check execution clients
	if slices.Contains(ELClients, normalizedName) {
		return ELClientType
	}

	return ""
}

// IsKnownClient checks if a client name is in our list of known clients.
func IsKnownClient(clientName string) bool {
	normalizedName := strings.ToLower(strings.TrimSpace(clientName))

	// Check all known clients
	allClients := append(CLClients, ELClients...)

	return slices.Contains(allClients, normalizedName)
}

// GetClientDisplayName returns the display name for a client.
func GetClientDisplayName(clientName string) string {
	normalizedName := strings.ToLower(strings.TrimSpace(clientName))

	if displayName, ok := DefaultDisplayNames[normalizedName]; ok {
		return displayName
	}

	// Fallback to capitalizing the first letter
	if len(clientName) > 0 {
		return strings.ToUpper(string(clientName[0])) + clientName[1:]
	}

	return clientName
}
