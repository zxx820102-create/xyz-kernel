package main

import (
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
)

// Z1220-24 (import half): a page on another local port shares the cookie
// (SameSite ignores ports), so /api/import must refuse foreign origins and
// non-JSON bodies before it writes anything.
func TestStudioImportRejectsCrossOrigin(t *testing.T) {
	f := newForgetFixture(t)
	h := newStudioHandler(f.dir, f.key, "test-token")
	body := `{"source":"text","filename":"x.md","content":"cross-port write probe"}`
	call := func(media, origin string) int {
		t.Helper()
		r := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8798/api/import", strings.NewReader(body))
		r.AddCookie(&http.Cookie{Name: studioCookieName, Value: "test-token"})
		if media != "" {
			r.Header.Set("Content-Type", media)
		}
		if origin != "" {
			r.Header.Set("Origin", origin)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code
	}
	before := forgetFiles(t, f.dir)
	for _, tc := range []struct {
		media, origin string
		want          int
	}{
		{"application/json", "http://evil.example", http.StatusForbidden},
		{"application/json", "http://127.0.0.1:9999", http.StatusForbidden},
		{"application/json", "http://localhost:8798", http.StatusForbidden},
		{"application/json", "null", http.StatusForbidden},
		{"text/plain", "http://127.0.0.1:8798", http.StatusBadRequest},
		{"text/plain", "", http.StatusBadRequest},
		{"application/x-www-form-urlencoded", "", http.StatusBadRequest},
		{"multipart/form-data; boundary=x", "", http.StatusBadRequest},
		{"", "", http.StatusBadRequest},
	} {
		if got := call(tc.media, tc.origin); got != tc.want {
			t.Fatalf("import media=%q origin=%q: got %d, want %d", tc.media, tc.origin, got, tc.want)
		}
	}
	if !reflect.DeepEqual(before, forgetFiles(t, f.dir)) {
		t.Fatal("rejected import changed the vault")
	}
	if got := call("application/json; charset=utf-8", "http://127.0.0.1:8798"); got != http.StatusOK {
		t.Fatalf("same-origin JSON import: got %d", got)
	}
	if got := call("application/json", ""); got != http.StatusOK {
		t.Fatalf("non-browser JSON import without Origin: got %d", got)
	}
	if reflect.DeepEqual(before, forgetFiles(t, f.dir)) {
		t.Fatal("accepted import did not write")
	}
}
