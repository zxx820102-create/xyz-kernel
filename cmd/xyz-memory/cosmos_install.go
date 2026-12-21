package main

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	core "github.com/zxx820102-create/xyz-kernel/kernel"
)

const maxCartridgeUpload = 16 << 20

var reSafeCartridge = regexp.MustCompile(`[^a-zA-Z0-9_-]+`)

func sanitizeCartridgeStem(raw string) (string, error) {
	base := filepath.Base(strings.TrimSpace(raw))
	base = strings.TrimSuffix(base, filepath.Ext(base))
	clean := strings.Trim(reSafeCartridge.ReplaceAllString(base, "-"), "-_")
	if clean == "" {
		return "", errors.New("invalid cartridge name")
	}
	if len(clean) > 48 {
		clean = clean[:48]
	}
	return strings.ToLower(clean), nil
}

// installVerifiedCartridge fail-closed verifies raw .xyz v2.0 causal cartridge bytes
// in a temporary file before atomically installing into <parent(vaultDir)>/capsules/<stem>.xyz.
func installVerifiedCartridge(vaultDir, rawName string, payload []byte) (map[string]any, error) {
	if len(payload) == 0 {
		return nil, errors.New("empty cartridge payload")
	}
	stem, err := sanitizeCartridgeStem(rawName)
	if err != nil {
		return nil, err
	}
	capDir := filepath.Join(filepath.Dir(filepath.Clean(vaultDir)), "capsules")
	if err := core.MkdirPrivate(capDir); err != nil {
		return nil, err
	}
	tmp, err := os.CreateTemp(capDir, ".verify-*.xyz.tmp")
	if err != nil {
		return nil, err
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()
	if _, err := tmp.Write(payload); err != nil {
		_ = tmp.Close()
		return nil, err
	}
	if err := tmp.Close(); err != nil {
		return nil, err
	}
	vc, err := loadVerifiedCosmosForVault(vaultDir, tmpPath)
	if err != nil {
		return nil, err
	}
	dstPath := filepath.Join(capDir, stem+".xyz")
	if err := os.Rename(tmpPath, dstPath); err != nil {
		return nil, err
	}
	cleanup = false
	cosmosCacheMu.Lock()
	delete(cosmosCache, tmpPath)
	delete(cosmosCache, dstPath)
	cosmosCacheMu.Unlock()
	vc.path = dstPath
	return cosmosSummaryMap(vc), nil
}

func handleStudioCosmosInstall(dir, token string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		writeStudioSecurityHeaders(w)
		if r.Method != http.MethodPost || !studioAuthed(r, token) {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		if !studioSameOrigin(w, r) {
			return
		}
		name := r.Header.Get("X-XYZ-Cartridge-Name")
		if name == "" {
			name = r.URL.Query().Get("name")
		}
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxCartridgeUpload))
		if err != nil {
			http.Error(w, "cartridge payload too large or unreadable", http.StatusBadRequest)
			return
		}
		summary, err := installVerifiedCartridge(dir, name, body)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(summary)
	}
}
