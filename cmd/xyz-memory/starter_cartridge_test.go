package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

func TestStudioStarterCartridgeOneClickMount(t *testing.T) {
	// No sample row has received a non-author verdict, including off-path edges.
	lines := strings.Split(strings.TrimSuffix(builtinStarterCartridgeTSV, "\n"), "\n")
	if len(lines) != 7 || lines[0] != chainTSVHeader {
		t.Fatal("expected the chain header and six starter rows")
	}
	for i, line := range lines[1:] {
		if fields := strings.Split(line, "\t"); len(fields) != 16 || fields[12] != "" {
			t.Errorf("starter row %d must have 16 fields and a blank 非作者判", i+1)
		}
	}

	parent := t.TempDir()
	vaultDir := filepath.Join(parent, "vault")
	h := handleStudioStarterCartridge(vaultDir, "tok-start")

	// Reject unauthenticated POST.
	unauth := httptest.NewRecorder()
	h.ServeHTTP(unauth, httptest.NewRequest(http.MethodPost, "/api/cosmos/starter", nil))
	if unauth.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", unauth.Code)
	}

	// Authenticated POST forges, verifies, and mounts starter-science.xyz in 1 click.
	req := httptest.NewRequest(http.MethodPost, "/api/cosmos/starter", nil)
	req.Header.Set("X-XYZ-Memory-Token", "tok-start")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var summary map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &summary); err != nil {
		t.Fatalf("decode summary: %v", err)
	}
	if summary["name"] != "starter-science" {
		t.Fatalf("expected starter-science, got %+v", summary)
	}
	// Verify it is now discoverable and traceable end-to-end.
	paths := discoverCausalCapsules(vaultDir)
	if len(paths) != 1 {
		t.Fatalf("expected 1 mounted starter cartridge, got %d", len(paths))
	}
	const target = "本机主权AI协同"
	cartName, p, err := resolveCosmosPathForVault(vaultDir, paths, "", target, "B")
	if err != nil || cartName != "starter-science" || len(p.Steps) == 0 {
		t.Fatalf("expected traceable path in starter-science, got cart=%q steps=%d err=%v", cartName, len(p.Steps), err)
	}
	if !p.ViaPending {
		t.Error("mode B should label the starter path as pending")
	}
	_, strict, err := resolveCosmosPathForVault(vaultDir, paths, "", target, "A")
	if err != nil || strict.Status != "不可达" {
		t.Errorf("mode A must exclude the starter path, got status=%q err=%v", strict.Status, err)
	}
}
