package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestStudioOneClickMCPConfigEndpoint(t *testing.T) {
	parent := t.TempDir()
	keyPath, vaultDir, _, err := prepareStartPaths(parent)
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

	for _, tc := range []struct {
		name, path string
		err        error
	}{
		{"lookup failed", "", errors.New("lookup failed")},
		{"error with path", filepath.Join(parent, "xyz-memory"), errors.New("invalid path")},
		{"empty path", "", nil},
		{"relative path", "xyz-memory", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := handleStudioMCPConfig(vaultDir, "tok123", func() (string, error) {
				return tc.path, tc.err
			})
			req := studioTestRequest(http.MethodGet, "/api/mcp-config", nil)
			req.Header.Set("X-XYZ-Memory-Token", "tok123")
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != http.StatusInternalServerError || json.Valid(rec.Body.Bytes()) {
				t.Errorf("expected 500 without an MCP config, got %d", rec.Code)
			}
		})
	}
}

func checkMCPConfig(t *testing.T, keyPath, vaultDir string) {
	t.Helper()
	exe := testExe("my tools", "xyz-memory") // where a program stays; from a temp folder there is no config, see below
	fakeExecutable(t, exe)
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
			Command string            `json:"command"`
			Args    []string          `json:"args"`
			Env     map[string]string `json:"env"`
		} `json:"mcpServers"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &parsed); err != nil {
		t.Fatalf("invalid json: %v", err)
	}
	server := parsed.Servers["xyz-memory"]
	if server.Command != exe {
		t.Errorf("MCP command = %q, want running executable %q", server.Command, exe)
	}
	if want := []string{"mcp", "--key", keyPath, "--dir", vaultDir}; !slices.Equal(server.Args, want) {
		t.Errorf("MCP args = %q, want %q", server.Args, want)
	}
	if got := server.Env["XYZ_MCP_AUDIT_LOG"]; got != filepath.Join(filepath.Dir(vaultDir), "mcp_audit.jsonl") {
		t.Errorf("unexpected audit log path %q", got)
	}
}

// A program in a temp folder is gone tomorrow, and so would be the connection.
func TestNoConnectionFromATemporaryPlace(t *testing.T) {
	h := handleStudioMCPConfig(filepath.Join(t.TempDir(), "vault"), "tok", func() (string, error) { return filepath.Join(t.TempDir(), "xyz-memory"), nil })
	req := studioTestRequest(http.MethodGet, "/api/mcp-config?format=guide", nil)
	req.Header.Set("X-XYZ-Memory-Token", "tok")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "挪到固定的文件夹") || strings.Contains(rec.Body.String(), "mcp add") {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
}

func TestTwoCommandsPastedTogether(t *testing.T) {
	if thenRun("windows") != "\n" || thenRun("darwin") != "; " {
		t.Errorf("%q %q", thenRun("windows"), thenRun("darwin"))
	}
}
