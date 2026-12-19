package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

func TestStudioOneClickMCPConfigEndpoint(t *testing.T) {
	parent := t.TempDir()
	vaultDir := filepath.Join(parent, "vault")
	keyPath := filepath.Join(parent, "vault.key")
	if err := initialize(keyPath); err != nil {
		t.Fatalf("init key: %v", err)
	}
	h := handleStudioMCPConfig(vaultDir, "tok123")

	// Unauthenticated request must fail closed.
	unauth := httptest.NewRecorder()
	h.ServeHTTP(unauth, httptest.NewRequest(http.MethodGet, "/api/mcp-config", nil))
	if unauth.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 without token, got %d", unauth.Code)
	}

	// Authenticated request returns ready-to-paste MCP config with WORM audit env.
	req := httptest.NewRequest(http.MethodGet, "/api/mcp-config", nil)
	req.Header.Set("X-XYZ-Memory-Token", "tok123")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	var parsed map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &parsed); err != nil {
		t.Fatalf("invalid json: %v", err)
	}
	raw := rec.Body.String()
	if !strings.Contains(raw, `"mcpServers"`) || !strings.Contains(raw, `"XYZ_MCP_AUDIT_LOG"`) || !strings.Contains(raw, `"--dir"`) {
		t.Fatalf("missing expected MCP config fields: %s", raw)
	}
}
