package main

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	core "github.com/zxx820102-create/xyz-kernel/kernel"
)

func TestHealPersistFailure(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "heal")
	s, err := NewHealingPortalServer(dir)
	if err != nil {
		t.Fatal(err)
	}
	root := s.sea.PublicRootHex()
	// Use the same deterministic obstruction on every OS, including privileged CI.
	logPath := filepath.Join(dir, "public_wishes.jsonl")
	if err := os.Mkdir(logPath, 0700); err != nil {
		t.Fatal(err)
	}
	checkHealPersistFailure(t, s, root)
	if err := s.sea.Close(); err != nil {
		t.Fatal(err)
	}
	// A failed write must never look successful. A restart while the directory
	// still occupies the log path must be rejected, not mistaken for an empty log.
	if broken, err := NewHealingPortalServer(dir); err == nil {
		_ = broken.sea.Close()
		t.Fatal("reopened with an unreadable log")
	} else if !errors.Is(err, core.ErrWishLogCorrupt) {
		t.Fatalf("unexpected restart error: %v", err)
	}
	// Only remove the empty directory injected by this test in its TempDir.
	if err := os.Remove(logPath); err != nil {
		t.Fatal(err)
	}
	reopened, err := NewHealingPortalServer(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.sea.Close()
	if reopened.sea.PublicRootHex() != root || len(reopened.sea.PublicWishes()) != 0 {
		t.Fatal("failed wish replayed")
	}
}

func checkHealPersistFailure(t *testing.T, s *HealingPortalServer, root string) {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/api/wish", strings.NewReader(`{"text":"synthetic","public":true}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)
	t.Logf("status=%d ok=%t", rec.Code, strings.Contains(rec.Body.String(), `"ok":true`))
	if rec.Code != 500 || strings.Contains(rec.Body.String(), `"ok"`) || !strings.Contains(rec.Body.String(), "保存") || strings.Contains(rec.Body.String(), "public_wishes") {
		t.Errorf("unexpected %d %s", rec.Code, rec.Body)
	}
	if len(s.wishes) != 0 || s.sea.PublicRootHex() != root {
		t.Error("failed wish became visible")
	}
}
