package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"testing"
)

// Z1221 one-door step 2: every state-changing (POST) Studio route refuses a
// foreign Origin, not only import and forget. A page on another local port
// shares the Studio cookie, so the cookie alone is not enough.
var studioPostRoutes = []struct{ path, body string }{
	{"/api/import", `{"source":"text","filename":"x.md","content":"origin probe"}`},
	{"/api/forget", `{"id":"deadbeef","confirmed":true}`},
	{"/api/excerpt", `{"ids":["deadbeef"]}`},
	{"/api/wisdom-capsule", `{"ids":["deadbeef"]}`},
	{"/api/failed-lesson", `{"ids":["deadbeef"]}`},
	{"/api/cosmos/install?name=origin-probe.xyz", "XYZ\x02BAD"},
	{"/api/cosmos/pack", `{"name":"origin-probe","content":"A -> B | mech | src"}`},
	{"/api/cosmos/starter", ""},
	{"/api/daily", `{"off":true}`},
	{"/api/key/split", "{}"},
	{"/api/key/verify-recovery", `{"share_a":"x","share_b":"y"}`},
}

func studioPostWithOrigin(h http.Handler, path, body, origin string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8798"+path, strings.NewReader(body))
	r.AddCookie(&http.Cookie{Name: studioCookieName, Value: "test-token"})
	r.Header.Set("Content-Type", "application/json")
	if origin != "" {
		r.Header.Set("Origin", origin)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func TestStudioEveryPostRouteRejectsForeignOrigin(t *testing.T) {
	f := newForgetFixture(t)
	h := newStudioHandler(f.dir, f.key, "test-token")
	for _, rt := range studioPostRoutes {
		for _, origin := range []string{"http://evil.example", "http://127.0.0.1:9999", "http://localhost:8798", "null"} {
			if got := studioPostWithOrigin(h, rt.path, rt.body, origin).Code; got != http.StatusForbidden {
				t.Errorf("POST %s origin=%q: got %d, want 403", rt.path, origin, got)
			}
		}
		// Same origin, and no Origin (curl, MCP bridge: a browser always sends one on POST), get past the gate.
		for _, origin := range []string{"", "http://127.0.0.1:8798"} {
			if got := studioPostWithOrigin(h, rt.path, rt.body, origin).Code; got == http.StatusForbidden || got == http.StatusUnauthorized {
				t.Errorf("POST %s origin=%q: refused with %d", rt.path, origin, got)
			}
		}
	}
}

// The foreign-origin refusals above must leave no cartridge behind.
func TestStudioForeignOriginInstallWritesNothing(t *testing.T) {
	f := newForgetFixture(t)
	h := newStudioHandler(f.dir, f.key, "test-token")
	for _, p := range []string{"/api/cosmos/starter", "/api/cosmos/install?name=origin-probe.xyz"} {
		if got := studioPostWithOrigin(h, p, "", "http://evil.example").Code; got != http.StatusForbidden {
			t.Fatalf("%s: got %d", p, got)
		}
	}
	if n := len(discoverCausalCapsules(f.dir)); n != 0 {
		t.Fatalf("foreign-origin POST left %d cartridge(s)", n)
	}
}

// Guard for routes added later: a POST with a foreign Origin must come back
// 401/405 (a GET-only route) or 403 on every route studio.go registers; anything
// else means a route that takes a write without the Origin gate. "/" only
// serves the page and is exempt.
func TestStudioNoRouteAcceptsForeignOriginPost(t *testing.T) {
	src, err := os.ReadFile("studio.go")
	if err != nil {
		t.Fatal(err)
	}
	paths := regexp.MustCompile(`mux\.HandleFunc\("(/[^"]+)"`).FindAllStringSubmatch(string(src), -1)
	if len(paths) < 15 {
		t.Fatalf("found only %d routes in studio.go; the scan is broken", len(paths))
	}
	f := newForgetFixture(t)
	h := newStudioHandler(f.dir, f.key, "test-token")
	for _, m := range paths {
		got := studioPostWithOrigin(h, m[1], "{}", "http://evil.example").Code
		if got != http.StatusUnauthorized && got != http.StatusForbidden && got != http.StatusMethodNotAllowed {
			t.Errorf("POST %s with foreign Origin: got %d, want 401, 403 or 405", m[1], got)
		}
	}
}
