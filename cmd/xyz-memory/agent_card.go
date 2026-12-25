package main

import (
	"encoding/json"
	"net/http"
	"path/filepath"
	"strings"
)

// localCapabilityDescriptor reports local protocols and verified cartridge
// metadata to authenticated Studio clients at /api/capabilities.
type localCapabilityDescriptor struct {
	Name         string                    `json:"name"`
	Version      string                    `json:"version"`
	Protocols    []string                  `json:"protocols"`
	Capabilities localCapabilityFlags      `json:"capabilities"`
	Cartridges   []localCapabilityCartItem `json:"cartridges"`
}

// The vault file stays on this computer; entries an AI reads through MCP go to
// that AI's service. MCP cannot change the vault: forget only returns steps, and what
// propose hands over is no memory until the owner saves it in Studio.
// hash_chain_audit_active reflects Studio's environment, not the MCP process's.
type localCapabilityFlags struct {
	VaultStoredLocally     bool `json:"vault_stored_locally"`
	AIReadsSentToAIService bool `json:"ai_reads_sent_to_ai_service"`
	ReadOnlyMCP            bool `json:"read_only_mcp"`
	ProposalsNeedOwner     bool `json:"mcp_proposals_need_owner"`
	MCPSearchMaxPerCall    int  `json:"mcp_search_max_per_call"`
	MCPSessionMaxDistinct  int  `json:"mcp_session_max_distinct"`
	HashChainAuditActive   bool `json:"hash_chain_audit_active"`
}

type localCapabilityCartItem struct {
	Name          string `json:"name"`
	RootMerkleHex string `json:"root_merkle_hex"`
	Signed        bool   `json:"signed"`
	Nodes         int    `json:"nodes"`
}

func handleStudioCapabilities(dir, token string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		writeStudioSecurityHeaders(w)
		if !studioAuthed(r, token) {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		card := localCapabilityDescriptor{
			Name:      "xyz-memory-dual-ark",
			Version:   "1.0.0",
			Protocols: []string{"mcp-stdio"},
			Capabilities: localCapabilityFlags{
				VaultStoredLocally:     true,
				AIReadsSentToAIService: true,
				ReadOnlyMCP:            false, // it can leave a sentence waiting for the owner
				ProposalsNeedOwner:     true,
				MCPSearchMaxPerCall:    mcpSearchMaxPerCall,
				MCPSessionMaxDistinct:  mcpSessionMaxDistinct,
				HashChainAuditActive:   mcpAuditLogPath() != "",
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
