package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestScanEvolutionLensLinksRealAssets(t *testing.T) {
	root := t.TempDir()
	mustMkdir := func(rel string) {
		if err := os.MkdirAll(filepath.Join(root, rel), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	mustWrite := func(rel, body string) {
		if err := os.WriteFile(filepath.Join(root, rel), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	mustMkdir("kernel")
	mustMkdir("examples/cartridges")
	mustMkdir("docs/adr")

	mustWrite("kernel/merkle_guard.go", "package kernel\n\nfunc MerkleCheck() {}\n")
	mustWrite("kernel/portable_capsule.go", "package kernel\n\nfunc PackCapsule() {}\n")
	mustWrite("examples/cartridges/sample.tsv", "seg\tfrom\tto\nZ0\t香农\t默克尔树与胶囊\nZ0\tA\tB\n")
	mustWrite("docs/adr/0001-capsule.md", "# ADR-0001 Universal Capsule\nUses portable_capsule.go and merkle.\n")
	mustWrite("docs/GOOD-FIRST-TASKS.md", "# Good First Tasks\n\n## Add a 3-line experience card\n### Fix one typo\n")

	st := scanEvolutionLens(root)
	if st.CartridgeCount != 1 || st.CartridgeRows != 2 {
		t.Fatalf("unexpected cartridge stats: %+v", st)
	}
	if st.ADRCount != 1 {
		t.Fatalf("expected 1 ADR, got %d", st.ADRCount)
	}
	if len(st.OpenTaskHints) != 2 {
		t.Fatalf("expected 2 task hints, got %+v", st.OpenTaskHints)
	}
	if len(st.Assets) != 2 {
		t.Fatalf("expected 2 assets, got %+v", st.Assets)
	}
	foundLink := false
	for _, a := range st.Assets {
		if len(a.Targets) > 0 {
			foundLink = true
		}
	}
	if !foundLink {
		t.Fatalf("expected at least one real kernel target link in %+v", st.Assets)
	}
}

func TestEvolutionLensHTTPRoute(t *testing.T) {
	root := t.TempDir()
	_ = os.MkdirAll(filepath.Join(root, "kernel"), 0o755)
	_ = os.WriteFile(filepath.Join(root, "kernel", "wish_core.go"), []byte("package kernel\n"), 0o600)

	mux := http.NewServeMux()
	registerEvolutionLensRoutes(mux, root)

	req := httptest.NewRequest(http.MethodGet, "/api/lens", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	var got evolutionLoopState
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("invalid json: %v", err)
	}
}
