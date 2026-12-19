package main

import (
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
)

func TestForgetStudio(t *testing.T) {
	f := newForgetFixture(t)
	h := newStudioHandler(f.dir, f.key, "test-token")
	call := func(method, path, body, token, media, origin string, want int) string {
		t.Helper()
		r := httptest.NewRequest(method, "http://127.0.0.1"+path, strings.NewReader(body))
		if token != "" {
			r.AddCookie(&http.Cookie{Name: studioCookieName, Value: token})
		}
		r.Header.Set("Content-Type", media)
		if origin != "" {
			r.Header.Set("Origin", origin)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != want || w.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("%s %s: got %d / %q, want %d / no-store", method, path, w.Code, w.Header().Get("Cache-Control"), want)
		}
		return strings.TrimSpace(w.Body.String())
	}
	const post, endpoint, token, media, origin = "POST", "/api/forget", "test-token", "application/json", "http://127.0.0.1"
	id := f.rows[1]["id"]
	body := `{"id":"` + id + `","confirm":true}`
	search := func() string { return call("GET", "/api/search?q="+f.rows[1]["text"], "", token, media, origin, 200) }
	if !strings.Contains(search(), id) {
		t.Fatal("missing record before test")
	}
	before := forgetFiles(t, f.dir)
	call("GET", endpoint, body, token, media, origin, 401)
	call(post, endpoint, body, "", media, origin, 401)
	call(post, endpoint, body, "wrong", media, origin, 401)
	call(post, endpoint, body, token, "text/plain", origin, 400)
	call(post, endpoint, body, token, media, "http://localhost:8000", 403)
	for _, invalid := range []string{"", `{}`, `{"confirm":true}`, `{"id":"` + id + `"}`, body + `{}`, body + strings.Repeat(" ", 4096), strings.Replace(body, "true", "false", 1), strings.Replace(body, id, id[:12], 1), strings.Replace(body, "true", `false,"confirm":true`, 1)} {
		call(post, endpoint, invalid, token, media, origin, 400)
	}
	if !reflect.DeepEqual(before, forgetFiles(t, f.dir)) {
		t.Fatal("invalid request changed the vault")
	}
	if got := call(post, endpoint, body, token, media+"; charset=utf-8", origin, 200); got != `{"forgotten":1}` {
		t.Fatal("unexpected Studio response")
	}
	after := forgetFiles(t, f.dir)
	if strings.Contains(search(), id) {
		t.Fatal("Studio can still find the record")
	}
	for _, path := range []string{"/api/excerpt", "/api/wisdom-capsule", "/api/failed-lesson"} {
		out := call(post, path, `{"ids":["`+id+`","`+f.rows[2]["id"]+`"]}`, token, media, origin, 200)
		if strings.Contains(out, f.rows[1]["text"]) || !strings.Contains(out, f.rows[2]["text"]) {
			t.Fatalf("stale selection at %s", path)
		}
	}
	if got := call(post, endpoint, body, token, media, "", 200); got != `{"forgotten":0}` || !reflect.DeepEqual(after, forgetFiles(t, f.dir)) {
		t.Fatal("repeat changed vault")
	}
	f.checkReceipt(t)
	f.checkViews(t, false)
	lock, err := lockForget(f.dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = lock.Close() })
	call(post, endpoint, strings.Replace(body, id, f.rows[0]["id"], 1), token, media, origin, 500)
	if err := lock.Close(); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(after, forgetFiles(t, f.dir)) {
		t.Fatal("failed request changed vault")
	}
}

func TestForgetStudioConfirmation(t *testing.T) {
	warning := "这条记忆会从本机删除，无法恢复"
	confirm := strings.Index(studioHTML, "if (!confirm('"+warning+"')) return;")
	send := strings.Index(studioHTML, "fetch('/api/forget'")
	if confirm < 0 || send <= confirm || strings.Count(studioHTML, warning) != 1 {
		t.Fatal("must confirm once before POST")
	}
	for _, s := range []string{"forgetMemory(m.id, forget, omit.checked)", "selected.delete(id)", "JSON.stringify({id, confirm: true, no_receipt: noReceipt})"} {
		if !strings.Contains(studioHTML, s) {
			t.Fatalf("missing Studio control %q", s)
		}
	}
}
