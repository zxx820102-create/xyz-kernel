package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

func TestStudioBarrowEfficiencyEndpoint(t *testing.T) {
	parent := t.TempDir()
	vaultDir := filepath.Join(parent, "vault")
	keyPath := filepath.Join(parent, "vault.key")
	if err := initialize(keyPath); err != nil {
		t.Fatalf("init key: %v", err)
	}
	key, err := loadKey(keyPath)
	if err != nil {
		t.Fatalf("load key: %v", err)
	}
	// Mount starter cartridge so VerifiedCausalEdges > 0.
	capBytes, err := forgeCausalCartridge(builtinStarterCartridgeTSV)
	if err != nil {
		t.Fatalf("forge starter: %v", err)
	}
	if _, err := installVerifiedCartridge(vaultDir, "starter-science", capBytes); err != nil {
		t.Fatalf("install starter: %v", err)
	}

	h := handleStudioEfficiency(vaultDir, key, "tok-eff")
	unauth := httptest.NewRecorder()
	h.ServeHTTP(unauth, httptest.NewRequest(http.MethodGet, "/api/efficiency", nil))
	if unauth.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 without token, got %d", unauth.Code)
	}

	req := httptest.NewRequest(http.MethodGet, "/api/efficiency", nil)
	req.Header.Set("X-XYZ-Memory-Token", "tok-eff")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	// AI reads go to the AI service, so a hard-coded "0 bytes uploaded" would be untrue.
	if strings.Contains(rec.Body.String(), "cloud_bytes_uploaded") {
		t.Fatalf("efficiency report still claims cloud_bytes_uploaded: %s", rec.Body.String())
	}
	var rep barrowEfficiencyReport
	if err := json.Unmarshal(rec.Body.Bytes(), &rep); err != nil {
		t.Fatalf("decode report: %v", err)
	}
	if rep.MountedCartridges != 1 || rep.VerifiedCausalEdges != 6 {
		t.Fatalf("unexpected efficiency report: %+v", rep)
	}
}
