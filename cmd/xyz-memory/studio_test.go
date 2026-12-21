package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestMultiVolumeAutoShardDedupSearchAndExcerpt(t *testing.T) {
	dir := t.TempDir()
	keyPath := filepath.Join(dir, "owner.key")
	vaultDir := filepath.Join(dir, "vault")
	if err := initialize(keyPath); err != nil {
		t.Fatalf("init-key: %v", err)
	}
	key, err := loadKey(keyPath)
	if err != nil {
		t.Fatalf("loadKey: %v", err)
	}

	var rows []record
	for i := 0; i < 5; i++ {
		src := "chatgpt"
		if i%2 == 1 {
			src = "claude"
		}
		rows = append(rows, makeRecord(src, strings.Repeat("a", 64), fmt.Sprintf("p%d", i), "user", fmt.Sprintf("healing memory #%d", i)))
	}

	// Auto-shard with 2 records per volume -> 3 encrypted volumes!
	added, skipped, written, err := ingestRecordsToDir(vaultDir, key, rows, 2)
	if err != nil || added != 5 || skipped != 0 || written != 3 {
		t.Fatalf("first ingest = (%d,%d,%d,%v), want (5,0,3,nil)", added, skipped, written, err)
	}
	// Re-importing the exact same 5 records must add 0 and skip 5.
	added2, skipped2, written2, err := ingestRecordsToDir(vaultDir, key, rows, 2)
	if err != nil || added2 != 0 || skipped2 != 5 || written2 != 0 {
		t.Fatalf("dup ingest = (%d,%d,%d,%v), want (0,5,0,nil)", added2, skipped2, written2, err)
	}
	// Cross-volume search with platform filter.
	res, err := searchVaultDir(vaultDir, key, "memory", "claude", 10)
	if err != nil || res.Volumes != 3 || res.Total != 5 || len(res.Matches) != 2 {
		t.Fatalf("searchVaultDir = %+v, err=%v", res, err)
	}
	// Selective handoff excerpt.
	md, err := buildHandoffExcerpt(vaultDir, key, []string{rows[0]["id"], rows[1]["id"]})
	if err != nil || !strings.Contains(md, "healing memory #0") || !strings.Contains(md, "healing memory #1") || strings.Contains(md, "healing memory #2") {
		t.Fatalf("unexpected excerpt: %q, err=%v", md, err)
	}
	// Conflicting record with same ID must fail closed.
	conflict := record{
		"id": rows[0]["id"], "source": "claude", "source_sha256": rows[0]["source_sha256"],
		"role": "user", "text": "tampered text", "visibility": "private",
	}
	if _, _, _, err := ingestRecordsToDir(vaultDir, key, []record{conflict}, 2); err != errDirConflict {
		t.Fatalf("expected errDirConflict, got %v", err)
	}
}

// httptest otherwise uses example.com for relative request paths.
func studioTestRequest(method, path string, body io.Reader) *http.Request {
	req := httptest.NewRequest(method, path, body)
	req.Host = "localhost"
	return req
}

func TestStudioHostGuard(t *testing.T) {
	t.Run("server-wide OPTIONS", checkStudioOptionsHost)
	const token = "test-token"
	h := newStudioHandler(t.TempDir(), [32]byte{}, token)
	get := func(host, path string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.Host = host
		req.Header.Set("X-XYZ-Memory-Token", token)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}
	for _, host := range []string{"localhost", "localhost:34567", "127.0.0.1", "127.0.0.1:80", "[::1]", "[::1]:65535"} {
		if rec := get(host, "/"); rec.Code != http.StatusOK {
			t.Errorf("local Host %q: got %d, want 200", host, rec.Code)
		}
	}
	// Check before token exchange, API dispatch and even ServeMux redirects.
	for _, path := range []string{"/?token=" + token, "/api/mcp-config", "/api/capabilities", "/unknown", "//api/search"} {
		rec := get("evil.example", path)
		if rec.Code != http.StatusForbidden || rec.Header().Get("Set-Cookie") != "" || rec.Header().Get("Location") != "" {
			t.Errorf("foreign Host at %s: got %d, want 403 without a cookie or redirect", path, rec.Code)
		}
	}
	for _, host := range []string{"", "evil.example:8798", "localhost.example", "127.0.0.2", "::1", "[::ffff:127.0.0.1]", "localhost:", "localhost:bad", "localhost:65536"} {
		if rec := get(host, "/"); rec.Code != http.StatusForbidden {
			t.Errorf("invalid Host %q: got %d, want 403", host, rec.Code)
		}
	}
}

// net/http may answer OPTIONS * before the handler sees the request.
func checkStudioOptionsHost(t *testing.T) {
	srv, ln, err := listenStudio(t.TempDir(), [32]byte{}, "127.0.0.1:0", io.Discard, false)
	if err != nil {
		t.Fatal(err)
	}
	go srv.Serve(ln)
	defer srv.Close()
	client := &http.Client{Transport: &http.Transport{}, Timeout: 5 * time.Second}
	defer client.CloseIdleConnections()
	for _, tc := range []struct {
		host string
		want int
	}{{ln.Addr().String(), http.StatusOK}, {"evil.example", http.StatusForbidden}} {
		req, err := http.NewRequest(http.MethodOptions, "http://"+ln.Addr().String(), nil)
		if err != nil {
			t.Fatal(err)
		}
		req.URL.Path = "*"
		req.Host = tc.host
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != tc.want {
			t.Errorf("OPTIONS * Host %q: got %d, want %d", tc.host, resp.StatusCode, tc.want)
		}
	}
}

func TestStudioHTTPFlowAndLoopbackGuard(t *testing.T) {
	if isLoopbackAddr("0.0.0.0:8798") || !isLoopbackAddr("127.0.0.1:8798") || !isLoopbackAddr("localhost:8798") || !isLoopbackAddr("[::1]:8798") {
		t.Fatalf("loopback guard mismatch")
	}

	dir := t.TempDir()
	keyPath := filepath.Join(dir, "owner.key")
	vaultDir := filepath.Join(dir, "vault")
	if err := initialize(keyPath); err != nil {
		t.Fatal(err)
	}
	key, err := loadKey(keyPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := serveStudio(vaultDir, key, "0.0.0.0:8798", io.Discard, false); err != errLoopback {
		t.Fatalf("expected errLoopback for 0.0.0.0, got %v", err)
	}

	tok := "test-studio-secret-token-123456"
	h := newStudioHandler(vaultDir, key, tok)

	// Unauthenticated API request must be rejected.
	r0 := httptest.NewRecorder()
	h.ServeHTTP(r0, studioTestRequest(http.MethodGet, "/api/search", nil))
	if r0.Code != http.StatusUnauthorized {
		t.Fatalf("unauth /api/search = %d, want 401", r0.Code)
	}

	// Token exchange sets HttpOnly cookie and 303 redirects to /.
	r1 := httptest.NewRecorder()
	h.ServeHTTP(r1, studioTestRequest(http.MethodGet, "/?token="+tok, nil))
	if r1.Code != http.StatusSeeOther || len(r1.Result().Cookies()) == 0 {
		t.Fatalf("token exchange = %d, cookies=%v", r1.Code, r1.Result().Cookies())
	}
	ck := r1.Result().Cookies()[0]

	// Authenticated GET / serves Studio HTML.
	reqHome := studioTestRequest(http.MethodGet, "/", nil)
	reqHome.AddCookie(ck)
	rHome := httptest.NewRecorder()
	h.ServeHTTP(rHome, reqHome)
	if rHome.Code != http.StatusOK || !strings.Contains(rHome.Body.String(), studioNameZH) {
		t.Fatalf("GET / = %d", rHome.Code)
	}

	// Import JSONL via /api/import.
	body := `{"source":"codex","filename":"chat.jsonl","content":"{\"role\":\"user\",\"text\":\"build sovereign memory\"}\n{\"role\":\"assistant\",\"text\":\"ready\"}"}`
	reqImp := studioTestRequest(http.MethodPost, "/api/import", strings.NewReader(body))
	reqImp.Header.Set("Content-Type", "application/json")
	reqImp.AddCookie(ck)
	rImp := httptest.NewRecorder()
	h.ServeHTTP(rImp, reqImp)
	if rImp.Code != http.StatusOK || !strings.Contains(rImp.Body.String(), `"added":2`) {
		t.Fatalf("POST /api/import = %d body=%s", rImp.Code, rImp.Body.String())
	}

	// Search via /api/search.
	reqSrch := studioTestRequest(http.MethodGet, "/api/search?q=sovereign&source=codex", nil)
	reqSrch.AddCookie(ck)
	rSrch := httptest.NewRecorder()
	h.ServeHTTP(rSrch, reqSrch)
	var sr vaultSearchResult
	if rSrch.Code != http.StatusOK || json.Unmarshal(rSrch.Body.Bytes(), &sr) != nil || len(sr.Matches) != 1 {
		t.Fatalf("GET /api/search = %d sr=%+v", rSrch.Code, sr)
	}

	// Excerpt via /api/excerpt.
	exBody, _ := json.Marshal(map[string][]string{"ids": {sr.Matches[0].ID}})
	reqEx := studioTestRequest(http.MethodPost, "/api/excerpt", bytes.NewReader(exBody))
	reqEx.AddCookie(ck)
	rEx := httptest.NewRecorder()
	h.ServeHTTP(rEx, reqEx)
	if rEx.Code != http.StatusOK || !strings.Contains(rEx.Body.String(), "build sovereign memory") {
		t.Fatalf("POST /api/excerpt = %d body=%s", rEx.Code, rEx.Body.String())
	}

	// CLI import-dir + stats-dir roundtrip.
	plainNote := makeRecord("text", strings.Repeat("b", 64), "p0", "note", "cli multi-vol note")
	enc, _ := encodeRows([]record{plainNote})
	var out bytes.Buffer
	if err := run([]string{"import-dir", "--key", keyPath, "--dir", vaultDir}, bytes.NewReader(enc), &out, false, false); err != nil {
		t.Fatalf("CLI import-dir: %v", err)
	}
	out.Reset()
	if err := run([]string{"stats-dir", "--key", keyPath, "--dir", vaultDir}, bytes.NewReader(nil), &out, false, false); err != nil {
		t.Fatalf("CLI stats-dir: %v", err)
	}
	if !strings.Contains(out.String(), "volumes=2 records=3") {
		t.Fatalf("unexpected stats-dir output: %q", out.String())
	}

	// Cover parseDirectInput plain text, xyz.memory.v1 JSON, and error paths.
	if rows, err := parseDirectInput("text", "a.md", []byte("hello world")); err != nil || len(rows) != 1 {
		t.Fatalf("plain text parse: %v %v", rows, err)
	}
	if rows, err := parseDirectInput("bad source!", "a.md", []byte("fallback source")); err != nil || rows[0]["source"] != "text" {
		t.Fatalf("fallback source parse: %v %v", rows, err)
	}
	if rows, err := parseDirectInput("text", "v1.json", enc); err != nil || len(rows) != 1 {
		t.Fatalf("v1 json parse: %v %v", rows, err)
	}
	if _, err := parseDirectInput("text", "empty.md", []byte("   ")); err != errFormat {
		t.Fatalf("empty parse expected errFormat, got %v", err)
	}

	// Cover Studio HTTP error/edge paths (404, unauth /, bad import, missing excerpt, bad methods, header token).
	for _, tc := range []struct {
		method, target, body string
		auth                 bool
		want                 int
	}{
		{http.MethodGet, "/nope", "", true, http.StatusNotFound},
		{http.MethodGet, "/", "", false, http.StatusUnauthorized},
		{http.MethodPost, "/api/import", "", false, http.StatusUnauthorized},
		{http.MethodPost, "/api/import", "{bad", true, http.StatusBadRequest},
		{http.MethodPost, "/api/import", `{"source":"text","filename":"e.md","content":"   "}`, true, http.StatusBadRequest},
		{http.MethodPost, "/api/excerpt", "", false, http.StatusUnauthorized},
		{http.MethodPost, "/api/excerpt", `{"ids":[]}`, true, http.StatusBadRequest},
		{http.MethodPost, "/api/excerpt", `{"ids":["` + strings.Repeat("f", 64) + `"]}`, true, http.StatusNotFound},
	} {
		req := studioTestRequest(tc.method, tc.target, strings.NewReader(tc.body))
		if tc.auth {
			req.Header.Set("X-XYZ-Memory-Token", tok)
		}
		if tc.method == http.MethodPost {
			req.Header.Set("Content-Type", "application/json")
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != tc.want {
			t.Fatalf("%s %s (auth=%v) = %d, want %d", tc.method, tc.target, tc.auth, rec.Code, tc.want)
		}
	}

	// Cover CLI --listen option parsing and empty import-dir rejection.
	if o, err := parse([]string{"studio", "--key", keyPath, "--dir", vaultDir, "--listen", "127.0.0.1:0"}); err != nil || o.listen != "127.0.0.1:0" {
		t.Fatalf("parse studio --listen: %+v %v", o, err)
	}
	if err := run([]string{"import-dir", "--key", keyPath, "--dir", vaultDir}, bytes.NewReader([]byte("{}")), &out, false, false); err != errFormat {
		t.Fatalf("bad import-dir expected errFormat, got %v", err)
	}
	if err := run([]string{"studio", "--key", keyPath, "--dir", vaultDir, "--listen", "0.0.0.0:8798"}, bytes.NewReader(nil), &out, false, false); err != errLoopback {
		t.Fatalf("non-loopback CLI studio expected errLoopback, got %v", err)
	}

	// Cover listenStudio on 127.0.0.1:0, bad addr, wrong-key vault load, and JSONL content fallback.
	if isLoopbackAddr("bad-addr-no-port") {
		t.Fatalf("expected bad addr false")
	}
	out.Reset()
	srv, ln, err := listenStudio(vaultDir, key, "127.0.0.1:0", &out, false)
	if err != nil || srv == nil || !strings.Contains(out.String(), "/?token=") {
		t.Fatalf("listenStudio: %v %q", err, out.String())
	}
	_ = ln.Close()

	var wrongKey [32]byte
	wrongKey[0] = 0xff
	if _, _, _, err := loadAllVolumeRecords(vaultDir, wrongKey); err == nil {
		t.Fatalf("expected wrong key failure")
	}
	if _, _, _, err := ingestRecordsToDir(vaultDir, key, []record{{"id": "bad"}}, 2); err != errFormat {
		t.Fatalf("expected errFormat on invalid record, got %v", err)
	}
	if rows, err := parseDirectInput("claude-code", "s.jsonl", []byte("\nnot-json\n{\"role\":\"other\",\"content\":\"via content\"}\n")); err != nil || len(rows) != 1 || rows[0]["role"] != "note" {
		t.Fatalf("jsonl content fallback: %+v %v", rows, err)
	}
	if _, err := listVaultVolumes(keyPath); err == nil {
		t.Fatalf("expected error listing non-dir path")
	}
	if _, err := searchVaultDir(vaultDir, wrongKey, "", "", 0); err == nil {
		t.Fatalf("expected wrong-key search error")
	}
	if _, err := buildHandoffExcerpt(vaultDir, wrongKey, []string{sr.Matches[0].ID}); err == nil {
		t.Fatalf("expected wrong-key excerpt error")
	}
	if err := runStatsDir(vaultRef{dir: vaultDir}, wrongKey, &out); err == nil {
		t.Fatalf("expected wrong-key stats-dir error")
	}
	if _, _, _, err := ingestRecordsToDir(vaultDir, wrongKey, []record{plainNote}, 0); err == nil {
		t.Fatalf("expected wrong-key ingest error")
	}
	if resEmpty, err := searchVaultDir(filepath.Join(dir, "missing-vault"), key, "", "", 5); err != nil || resEmpty.Total != 0 {
		t.Fatalf("missing vault dir should return 0: %+v %v", resEmpty, err)
	}

	// Cover wisdom capsule sanitization endpoint + CLI import-folder batch ingestion.
	srcFolder := filepath.Join(dir, "batch-src")
	if err := os.MkdirAll(srcFolder, 0o755); err != nil {
		t.Fatal(err)
	}
	rawNote := "contact me at user@example.com or /" + "Users" + "/demo/file and 13812345678"
	if err := os.WriteFile(filepath.Join(srcFolder, "n1.md"), []byte(rawNote), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(srcFolder, "skip.bin"), []byte("ignored"), 0o600); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	if err := run([]string{"import-folder", "--key", keyPath, "--dir", vaultDir, "--from", srcFolder, "--source", "text"}, bytes.NewReader(nil), &out, false, false); err != nil {
		t.Fatalf("CLI import-folder: %v", err)
	}
	if !strings.Contains(out.String(), "files=1 added=1") {
		t.Fatalf("unexpected import-folder output: %q", out.String())
	}
	sr2, err := searchVaultDir(vaultDir, key, "contact me", "text", 5)
	if err != nil || len(sr2.Matches) != 1 {
		t.Fatalf("search imported folder note: %+v %v", sr2, err)
	}
	wBody, _ := json.Marshal(map[string][]string{"ids": {sr2.Matches[0].ID}})
	reqW := studioTestRequest(http.MethodPost, "/api/wisdom-capsule", bytes.NewReader(wBody))
	reqW.Header.Set("X-XYZ-Memory-Token", tok)
	rW := httptest.NewRecorder()
	h.ServeHTTP(rW, reqW)
	if rW.Code != http.StatusOK || strings.Contains(rW.Body.String(), "user@example.com") || strings.Contains(rW.Body.String(), "13812345678") || !strings.Contains(rW.Body.String(), "[redacted-email]") {
		t.Fatalf("wisdom capsule sanitization failed: %d %s", rW.Code, rW.Body.String())
	}
	reqWBad := studioTestRequest(http.MethodPost, "/api/wisdom-capsule", strings.NewReader(`{"ids":[]}`))
	reqWBad.Header.Set("X-XYZ-Memory-Token", tok)
	rWBad := httptest.NewRecorder()
	h.ServeHTTP(rWBad, reqWBad)
	if rWBad.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 on empty wisdom ids, got %d", rWBad.Code)
	}
	if err := importFolderToDir(vaultRef{dir: vaultDir}, filepath.Join(dir, "no-such-dir"), "text", key, &out); err == nil {
		t.Fatalf("expected error on missing src folder")
	}
	emptyDir := filepath.Join(dir, "empty-src")
	_ = os.MkdirAll(filepath.Join(emptyDir, "subdir"), 0o755)
	_ = os.WriteFile(filepath.Join(emptyDir, "empty.md"), []byte(""), 0o600)
	if err := importFolderToDir(vaultRef{dir: vaultDir}, emptyDir, "text", key, &out); err != errFormat {
		t.Fatalf("expected errFormat on empty src folder, got %v", err)
	}
	reqWUnauth := studioTestRequest(http.MethodPost, "/api/wisdom-capsule", strings.NewReader(`{"ids":["x"]}`))
	rWUnauth := httptest.NewRecorder()
	h.ServeHTTP(rWUnauth, reqWUnauth)
	if rWUnauth.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 on unauth wisdom-capsule, got %d", rWUnauth.Code)
	}
	reqWMiss := studioTestRequest(http.MethodPost, "/api/wisdom-capsule", strings.NewReader(`{"ids":["`+strings.Repeat("e", 64)+`"]}`))
	reqWMiss.Header.Set("X-XYZ-Memory-Token", tok)
	rWMiss := httptest.NewRecorder()
	h.ServeHTTP(rWMiss, reqWMiss)
	if rWMiss.Code != http.StatusNotFound {
		t.Fatalf("expected 404 on unknown wisdom-capsule id, got %d", rWMiss.Code)
	}
	if _, err := buildWisdomCapsule(vaultDir, wrongKey, []string{sr2.Matches[0].ID}); err == nil {
		t.Fatalf("expected error on wrong key buildWisdomCapsule")
	}

	// Cover read-only MCP stdio server (initialize, tools/list, stats, search, notification, errors).
	mcpIn := strings.Join([]string{
		`{"jsonrpc":"2.0","id":1,"method":"initialize"}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"xyz_memory_stats","arguments":{}}}`,
		`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"xyz_memory_search","arguments":{"query":"sovereign","source":"codex"}}}`,
		`{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"no_such_tool","arguments":{}}}`,
		`{"jsonrpc":"2.0","id":6,"method":"unknown/method"}`,
		`not-valid-json`,
	}, "\n") + "\n"
	out.Reset()
	if err := run([]string{"mcp", "--key", keyPath, "--dir", vaultDir}, strings.NewReader(mcpIn), &out, false, false); err != nil {
		t.Fatalf("CLI mcp: %v", err)
	}
	mcpOut := out.String()
	if !strings.Contains(mcpOut, `"xyz_memory_search"`) || !strings.Contains(mcpOut, "build sovereign memory") || !strings.Contains(mcpOut, `"method not found"`) || !strings.Contains(mcpOut, `"parse error"`) {
		t.Fatalf("unexpected MCP output: %s", mcpOut)
	}

	// Cover offline bilingual fuzzy/semantic recall across encrypted .xyze volumes.
	if sc := scoreFuzzyMatch("主权记忆", "build sovereign memory"); sc <= 0 || sc >= 2.0 {
		t.Fatalf("expected bilingual fuzzy match score in (0,2), got %v", sc)
	}
	if sc := scoreFuzzyMatch("!!!", "hello"); sc != 0 {
		t.Fatalf("punctuation-only query should score 0, got %v", sc)
	}
	if sc := scoreFuzzyMatch("愿", "写下一个心愿"); sc <= 0 {
		t.Fatalf("single CJK char query should match")
	}
	srFuzzy, err := searchVaultDir(vaultDir, key, "主权记忆", "codex", 5)
	if err != nil || len(srFuzzy.Matches) != 1 || !strings.Contains(srFuzzy.Matches[0].Text, "build sovereign memory") {
		t.Fatalf("bilingual fuzzy vault search failed: %+v %v", srFuzzy, err)
	}
}
