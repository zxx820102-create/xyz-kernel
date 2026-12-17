package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestHealPersistFailure(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "heal")
	s, err := NewHealingPortalServer(dir)
	if err != nil {
		t.Fatal(err)
	}
	root := s.sea.PublicRootHex()
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		if err := os.Mkdir(filepath.Join(dir, "public_wishes.jsonl"), 0700); err != nil {
			t.Fatal(err)
		}
	} else {
		if err := os.Chmod(dir, 0500); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if err := os.Chmod(dir, 0700); err != nil {
				t.Error(err)
			}
		})
	}
	checkHealPersistFailure(t, s, root)
	if err := s.sea.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := NewHealingPortalServer(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.sea.Close()
	if reopened.sea.PublicRootHex() != root {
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
