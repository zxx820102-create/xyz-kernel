package main

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
)

// barrowEfficiencyReport exposes factual, non-gamified local information-efficiency
// telemetry: encrypted volume compactness, zero-cloud bytes retained locally,
// verified public causal cartridges mounted, and local unanchored hash-chain audit status.
type barrowEfficiencyReport struct {
	EncryptedVolumes     int   `json:"encrypted_volumes"`
	EncryptedRecords     int   `json:"encrypted_records"`
	VaultDiskBytes       int64 `json:"vault_disk_bytes"`
	BytesPerRecord       int64 `json:"bytes_per_record"`
	MountedCartridges    int   `json:"mounted_cartridges"`
	VerifiedCausalEdges  int   `json:"verified_causal_edges"`
	CloudBytesUploaded   int64 `json:"cloud_bytes_uploaded"`
	HashChainAuditActive bool  `json:"hash_chain_audit_active"`
}

func computeBarrowEfficiency(dir string, key [32]byte) (barrowEfficiencyReport, error) {
	stats, err := vaultStatsDir(dir, key)
	if err != nil {
		return barrowEfficiencyReport{}, err
	}
	var diskBytes int64
	if entries, err := os.ReadDir(dir); err == nil {
		for _, e := range entries {
			if !e.IsDir() && filepath.Ext(e.Name()) == ".xyze" {
				if info, err := e.Info(); err == nil {
					diskBytes += info.Size()
				}
			}
		}
	}
	var bpr int64
	if stats.Total > 0 {
		bpr = diskBytes / int64(stats.Total)
	}
	carts := discoverCausalCapsules(dir)
	edges := 0
	mounted := 0
	for _, p := range carts {
		if vc, err := loadVerifiedCosmosForVault(dir, p); err == nil {
			mounted++
			edges += vc.manifest.EdgeCount
		}
	}
	return barrowEfficiencyReport{
		EncryptedVolumes:     stats.Volumes,
		EncryptedRecords:     stats.Total,
		VaultDiskBytes:       diskBytes,
		BytesPerRecord:       bpr,
		MountedCartridges:    mounted,
		VerifiedCausalEdges:  edges,
		CloudBytesUploaded:   0,
		HashChainAuditActive: mcpAuditLogPath() != "",
	}, nil
}

func handleStudioEfficiency(dir string, key [32]byte, token string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		writeStudioSecurityHeaders(w)
		if r.Method != http.MethodGet || !studioAuthed(r, token) {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		rep, err := computeBarrowEfficiency(dir, key)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_ = json.NewEncoder(w).Encode(rep)
	}
}
