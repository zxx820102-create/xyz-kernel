package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

// Store inert markup through both write paths, reopen from disk, then check
// the actual DOM when XYZ_TEST_CHROME points at a local Chrome executable.
func TestStoredWishMarkup(t *testing.T) {
	dir := t.TempDir()
	open := func() http.Handler {
		h, err := newWarmHumanAppHandler(dir)
		if err != nil {
			t.Fatal(err)
		}
		return h
	}
	h := open()
	marker := func(name string) string { return "<b data-probe='" + name + "'>" + name + "</b>" }
	post := func(path string, data map[string]string) string {
		raw, _ := json.Marshal(data)
		return warmRequest(t, h, "POST", path, string(raw), 200)
	}
	var wish struct{ ID string }
	raw := post("/api/wish", map[string]string{"author": marker("author"), "text": marker("wish")})
	if err := json.Unmarshal([]byte(raw), &wish); err != nil || wish.ID == "" {
		t.Fatal("missing wish")
	}
	post("/api/offer", map[string]string{"wish_id": wish.ID, "helper": marker("helper"), "message": marker("message")})
	h = open()
	var state struct{ Wishes []map[string]any }
	if err := json.Unmarshal([]byte(warmRequest(t, h, "GET", "/api/state", "", 200)), &state); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, w := range state.Wishes {
		if w["id"] == wish.ID {
			found = w["author_name"] == marker("author") && w["text"] == marker("wish") && w["offer_name"] == marker("helper") && w["offer_message"] == marker("message")
		}
	}
	if !found {
		t.Fatal("missing stored markup after restart")
	}
	page := warmRequest(t, h, "GET", "/", "", 200)
	for _, sink := range []string{"innerHTML", "outerHTML", "insertAdjacentHTML", "document.write"} {
		if strings.Contains(page, sink) {
			t.Errorf("unsafe renderer: %s", sink)
		}
	}
	t.Run("Chrome", func(t *testing.T) {
		chrome := os.Getenv("XYZ_TEST_CHROME")
		if chrome == "" {
			t.Skip("set XYZ_TEST_CHROME to check the rendered DOM")
		}
		srv := httptest.NewServer(h)
		defer srv.Close()
		ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
		defer cancel()
		dom, err := exec.CommandContext(ctx, chrome, "--headless", "--disable-background-networking", "--no-first-run", "--user-data-dir="+t.TempDir(), "--virtual-time-budget=4000", "--dump-dom", srv.URL).Output()
		if err != nil {
			t.Fatal(err)
		}
		for _, key := range []string{"author", "wish", "helper", "message"} {
			expected := "&lt;b data-probe='" + key + "'&gt;" + key + "&lt;/b&gt;"
			if !strings.Contains(string(dom), expected) || strings.Contains(string(dom), "<b data-probe=") {
				t.Errorf("%s was not rendered as literal text", key)
			}
		}
	})
}
