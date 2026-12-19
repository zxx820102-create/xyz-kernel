package main

import (
	"encoding/json"
	"net/http"
	"path/filepath"
	"strings"
)

// localCapabilityDescriptor exposes a read-only local capability manifest at
// /.well-known/agent-card.json for loopback MCP clients. It publishes ONLY local
// protocol metadata and verified public cartridge root hashes, never private
// .xyze vault records or secrets.
type localCapabilityDescriptor struct {
	Name         string                    `json:"name"`
	Version      string                    `json:"version"`
	Protocols    []string                  `json:"protocols"`
	Capabilities localCapabilityFlags      `json:"capabilities"`
	Cartridges   []localCapabilityCartItem `json:"cartridges"`
}

type localCapabilityFlags struct {
	LocalOnly            bool `json:"local_only"`
	ReadOnlyMCP          bool `json:"read_only_mcp"`
	HashChainAuditActive bool `json:"hash_chain_audit_active"`
	ZeroCloudUpload      bool `json:"zero_cloud_upload"`
}

type localCapabilityCartItem struct {
	Name          string `json:"name"`
	RootMerkleHex string `json:"root_merkle_hex"`
	Signed        bool   `json:"signed"`
	Nodes         int    `json:"nodes"`
}

func handleWellKnownAgentCard(dir string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		writeStudioSecurityHeaders(w)
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		card := localCapabilityDescriptor{
			Name:      "xyz-memory-dual-ark",
			Version:   "1.0.0",
			Protocols: []string{"mcp-stdio"},
			Capabilities: localCapabilityFlags{
				LocalOnly:            true,
				ReadOnlyMCP:          true,
				HashChainAuditActive: mcpAuditLogPath() != "",
				ZeroCloudUpload:      true,
			},
			Cartridges: []localCapabilityCartItem{},
		}
		for _, p := range discoverCausalCapsules(dir) {
			if vc, err := loadVerifiedCosmosForVault(dir, p); err == nil {
				card.Cartridges = append(card.Cartridges, localCapabilityCartItem{
					Name:          strings.TrimSuffix(filepath.Base(vc.path), ".xyz"),
					RootMerkleHex: vc.rootMerkleHex,
					Signed:        vc.signerPubHex != "",
					Nodes:         vc.manifest.NodeCount,
				})
			}
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_ = json.NewEncoder(w).Encode(card)
	}
}
