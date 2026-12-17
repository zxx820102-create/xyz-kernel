package main

import (
	"encoding/json"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
)

func TestWritePolicy(t *testing.T) {
	h, tok := guardedWarm(t, t.TempDir())
	const base = "http://127.0.0.1:8788"
	login := do(h, "GET", base+"/?token="+tok, "", nil)
	ck := login.Result().Cookies()[0]
	for _, c := range []struct {
		name, origin, site, content string
		want                        int
	}{
		{"foreignOrigin", "http://127.0.0.1:9999", "same-origin", "application/json", 403},
		{"wrongScheme", "https://127.0.0.1:8788", "", "application/json", 403},
		{"opaque", "null", "", "application/json", 403},
		{"sameSite", base, "same-site", "application/json", 403},
		{"crossSite", "", "cross-site", "application/json", 403},
		{"bothBad", "http://127.0.0.1:9999", "same-site", "text/plain", 403},
		{"plain", base, "same-origin", "text/plain", 415},
		{"missing", base, "same-origin", "", 415},
		{"suffix", base, "same-origin", "application/jsonx", 415},
		{"duplicateOrigin", base, "same-origin", "application/json", 403},
		{"duplicateType", base, "same-origin", "application/json", 415},
		{"duplicateSite", base, "same-origin", "application/json", 403},
		{"good", base, "same-origin", "application/json; charset=utf-8", 200},
		{"direct", base, "none", "application/json", 200},
	} {
		t.Run(c.name, func(t *testing.T) {
			req := httptest.NewRequest("POST", base+"/api/wish", strings.NewReader(`{"text":"`+c.name+`"}`))
			req.AddCookie(ck)
			for k, v := range map[string]string{"Origin": c.origin, "Sec-Fetch-Site": c.site, "Content-Type": c.content} {
				if v != "" {
					req.Header.Set(k, v)
				}
			}
			switch c.name {
			case "duplicateOrigin":
				req.Header.Add("Origin", "null")
			case "duplicateType":
				req.Header.Add("Content-Type", "text/plain")
			case "duplicateSite":
				req.Header.Add("Sec-Fetch-Site", "same-site")
			}
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != c.want {
				t.Errorf("got %d want %d", rec.Code, c.want)
			}
			state := do(h, "GET", base+"/api/state", "", map[string]string{"X-XYZ-Token": tok})
			if state.Code != 200 || strings.Contains(state.Body.String(), `"text":"`+c.name+`"`) != (c.want == 200) {
				t.Error("unexpected persisted state")
			}
		})
	}
}

func TestLocalAccessDocs(t *testing.T) {
	for _, file := range []string{"README.md", "docs/START-HERE.md", "docs/CONTRIBUTE-BY-ROLE.md"} {
		doc := readRepoFile(t, file)
		if !strings.Contains(doc, "LOCAL-APP-SECURITY.md") || file == "README.md" && (!strings.Contains(doc, "403") || !strings.Contains(doc, "/?token=")) {
			t.Errorf("missing local login instructions: %s", file)
		}
	}
}

func TestCustomTokenCookie(t *testing.T) {
	tok := "valid-long-token+星"
	h := guardWithToken(http.NotFoundHandler(), tok)
	login := do(h, "GET", "/?token="+url.QueryEscape(tok), "", nil)
	req := httptest.NewRequest("GET", "/", nil)
	req.AddCookie(login.Result().Cookies()[0])
	if !requestHasToken(req, tok) {
		t.Fatal("custom token did not round trip")
	}
}

func TestThreePortCookies(t *testing.T) {
	jar, _ := cookiejar.New(nil)
	ports := []string{"8788", "8796", "8799"}
	for _, port := range ports {
		h := guardWithToken(http.NotFoundHandler(), "local-"+port)
		req := httptest.NewRequest("GET", "http://127.0.0.1:"+port+"/?token=local-"+port, nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		cookies := rec.Result().Cookies()
		if len(cookies) != 1 || cookies[0].Name != "xyz_token_"+port {
			t.Errorf("wrong cookie for %s", port)
		}
		jar.SetCookies(req.URL, cookies)
	}
	for _, port := range ports {
		req := httptest.NewRequest("GET", "http://127.0.0.1:"+port+"/", nil)
		for _, ck := range jar.Cookies(req.URL) {
			req.AddCookie(ck)
		}
		if !requestHasToken(req, "local-"+port) || requestHasToken(req, "local-other") {
			t.Errorf("cookie mismatch for %s", port)
		}
	}
}

func TestPeerAllowlist(t *testing.T) {
	var calls atomic.Int32
	dst := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { calls.Add(1); w.Write([]byte("{}")) }))
	defer dst.Close()
	redirect := httptest.NewServer(http.RedirectHandler(dst.URL, http.StatusTemporaryRedirect))
	defer redirect.Close()
	post := func(allow, target string, want int) {
		t.Helper()
		t.Setenv("XYZ_SYNC_PEERS", allow)
		h, tok := guardedWarm(t, t.TempDir())
		body, _ := json.Marshal(map[string]string{"peer_url": target})
		rec := do(h, "POST", "/api/sync-peer", string(body), map[string]string{"X-XYZ-Token": tok, "Content-Type": "application/json"})
		if rec.Code != want {
			t.Errorf("got %d want %d", rec.Code, want)
		}
		if calls.Load() != 0 {
			t.Error("unapproved destination contacted")
		}
	}
	post("", dst.URL, 403)
	post(redirect.URL, dst.URL, 403)
	post(redirect.URL, strings.Replace(dst.URL, "http://", "http://"+strings.TrimPrefix(redirect.URL, "http://")+"@", 1), 403)
	post(dst.URL, dst.URL+"/other", 403)
	post(dst.URL, dst.URL+"?q=x", 403)
	post(redirect.URL, redirect.URL, 502)
}

// Use a permitted loopback peer here so the allowlist cannot mask a broken origin check.
func TestSyncBrowserOrigin(t *testing.T) {
	var calls atomic.Int32
	dst := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.Write([]byte("{}"))
	}))
	defer dst.Close()
	t.Setenv("XYZ_SYNC_PEERS", dst.URL)
	h, tok := guardedWarm(t, t.TempDir())
	const base = "http://127.0.0.1:8788"
	login := do(h, "GET", base+"/?token="+tok, "", nil)
	cookie := login.Result().Cookies()[0]
	body, _ := json.Marshal(map[string]string{"peer_url": dst.URL})
	for _, c := range []struct {
		origin, site, media string
		want                int
		calls               int32
	}{
		{"http://127.0.0.1:9999", "same-site", "text/plain", 403, 0},
		{"http://127.0.0.1:9999", "same-origin", "application/json", 403, 0},
		{base, "same-origin", "text/plain", 415, 0},
		{base, "same-origin", "application/json", 200, 2}, // A2CODE：先探差量接口（1 次），对端不认就退回整份同步（再 1 次）
	} {
		rec := do(h, "POST", base+"/api/sync-peer", string(body), map[string]string{"Cookie": cookie.Name + "=" + cookie.Value, "Origin": c.origin, "Sec-Fetch-Site": c.site, "Content-Type": c.media})
		if rec.Code != c.want || calls.Load() != c.calls {
			t.Errorf("sync got HTTP %d and %d calls, want %d and %d", rec.Code, calls.Load(), c.want, c.calls)
		}
	}
}

func TestLocalTokenMinimum(t *testing.T) {
	for _, v := range []string{"a", "  12345678901 ", "短口令四", "   "} {
		if _, err := resolveBindAuth("127.0.0.1:1", false, envOf(map[string]string{lanTokenEnv: v})); err == nil {
			t.Errorf("accepted short loopback token %q", v)
		}
	}
	if _, err := resolveBindAuth("localhost:1", false, envOf(map[string]string{lanTokenEnv: "123456789012"})); err != nil {
		t.Fatal(err)
	}
}

func TestHealPrivateDirectory(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("TMPDIR", t.TempDir())
	dir, err := healDataDir()
	if err != nil || dir != filepath.Join(home, ".xyz", "heal") {
		t.Fatalf("unexpected data directory %q: %v", dir, err)
	}
	p, err := writeTokenFile(dir, "test")
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS == "windows" {
		return
	}
	for path, want := range map[string]os.FileMode{dir: 0700, p: 0600} {
		st, err := os.Stat(path)
		if err != nil || st.Mode().Perm() != want {
			t.Errorf("wrong permissions on %s", path)
		}
	}
}

func TestWritePolicyOtherServices(t *testing.T) {
	portal, err := NewHealingPortalServer(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer portal.sea.Close()
	mux := http.NewServeMux()
	registerLHIRoutes(mux, newSSEHub())
	for path, h := range map[string]http.Handler{"/api/wish": portal.Handler(), "/api/lhi/event?kind=care": onlyMethods(mux, atlasLiveMethods)} {
		for _, tc := range []struct {
			origin, media string
			want          int
		}{{"null", "application/json", 403}, {"", "text/plain", 415}, {"", "application/json", 200}} {
			hdr := map[string]string{"Content-Type": tc.media}
			if tc.origin != "" {
				hdr["Origin"] = tc.origin
			}
			if got := do(h, "POST", path, `{"text":"synthetic"}`, hdr).Code; got != tc.want {
				t.Errorf("%s got %d want %d", path, got, tc.want)
			}
		}
	}
}
