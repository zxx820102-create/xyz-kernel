package main

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

// Studio gets the volume name, never the ID, and its page says the same
// things the terminal says: permanent, and remembering by hand brings it back.
func TestStudioSearchNamesHiddenVolume(t *testing.T) {
	f := newForgetFixture(t)
	f.restoredCopy(t)
	const tok = "studio-hidden-test-token-123456"
	h := newStudioHandler(f.dir, f.key, tok)
	r := httptest.NewRecorder()
	h.ServeHTTP(r, studioTestRequest(http.MethodGet, "/?token="+tok, nil))
	req := studioTestRequest(http.MethodGet, "/api/search?q="+url.QueryEscape(f.rows[0]["text"]), nil)
	req.AddCookie(r.Result().Cookies()[0])
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	body := rec.Body.String()
	if rec.Code != 200 || !strings.Contains(body, `"hidden_volumes":[{"volume":"vol-restored.xyze"}]`) || strings.Contains(body, f.rows[1]["id"]) {
		t.Fatalf("search reply: %d %s", rec.Code, body)
	}
	for _, s := range []string{"d.hidden_volumes", "d.receipts_unreadable", "永久删除", "permanently"} {
		if !strings.Contains(studioHTML, s) {
			t.Errorf("page lacks %q", s)
		}
	}
}
