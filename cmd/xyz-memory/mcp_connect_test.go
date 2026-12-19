package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"testing"
)

func TestStudioOneClickMCPConfigEndpoint(t *testing.T) {
	parent := t.TempDir()
	keyPath, vaultDir, err := prepareStartPaths(parent)
	if err != nil {
		t.Fatal(err)
	}
	checkMCPConfig(t, keyPath, vaultDir)
	// A similarly named file must not displace the key used by start.
	if err := initialize(filepath.Join(parent, "vault.key")); err != nil {
		t.Fatal(err)
	}
	checkMCPConfig(t, keyPath, vaultDir)
	// A missing key must not switch the client to an unrelated default vault.
	other := t.TempDir()
	checkMCPConfig(t, filepath.Join(other, "owner.key"), filepath.Join(other, "vault"))
}

func checkMCPConfig(t *testing.T, keyPath, vaultDir string) {
	t.Helper()
	h := newStudioHandler(vaultDir, [32]byte{}, "tok123")

	// Unauthenticated request must fail closed.
	unauth := httptest.NewRecorder()
	h.ServeHTTP(unauth, studioTestRequest(http.MethodGet, "/api/mcp-config", nil))
	if unauth.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 without token, got %d", unauth.Code)
	}

	// Authenticated requests include the local audit log path in the MCP config.
	req := studioTestRequest(http.MethodGet, "/api/mcp-config", nil)
	req.Header.Set("X-XYZ-Memory-Token", "tok123")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	var parsed struct {
		Servers map[string]struct {
			Args []string          `json:"args"`
			Env  map[string]string `json:"env"`
		} `json:"mcpServers"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &parsed); err != nil {
		t.Fatalf("invalid json: %v", err)
	}
	server := parsed.Servers["xyz-memory"]
	if want := []string{"mcp", "--key", keyPath, "--dir", vaultDir}; !slices.Equal(server.Args, want) {
		t.Errorf("MCP args = %q, want %q", server.Args, want)
	}
	if got := server.Env["XYZ_MCP_AUDIT_LOG"]; got != filepath.Join(filepath.Dir(vaultDir), "mcp_audit.jsonl") {
		t.Errorf("unexpected audit log path %q", got)
	}
}
