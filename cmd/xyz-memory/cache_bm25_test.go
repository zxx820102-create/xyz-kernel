package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestVaultCacheHitIncrementalBM25AndConflictFreeNames(t *testing.T) {
	dir := t.TempDir()
	keyPath := filepath.Join(dir, "owner.key")
	if err := initialize(keyPath); err != nil {
		t.Fatal(err)
	}
	key, err := loadKey(keyPath)
	if err != nil {
		t.Fatal(err)
	}
	vaultDir := filepath.Join(dir, "vault")

	r1 := makeRecord("chatgpt", hash, "p1", "user", "common note about routine daily sync")
	r2 := makeRecord("claude", hash, "p2", "assistant", "common note about rare quantum entanglement cryptography")
	r3 := makeRecord("text", hash, "p3", "note", "common note about routine meeting recap")
	added, skipped, written, err := ingestRecordsToDir(vaultDir, key, []record{r1, r2, r3}, 2)
	if err != nil || added != 3 || skipped != 0 || written != 2 {
		t.Fatalf("ingest: added=%d skipped=%d written=%d err=%v", added, skipped, written, err)
	}

	vols, err := listVaultVolumes(vaultDir)
	if err != nil || len(vols) != 2 {
		t.Fatalf("vols: %v %v", vols, err)
	}
	for _, vp := range vols {
		base := filepath.Base(vp)
		if !strings.HasPrefix(base, "vol-20") || !strings.HasSuffix(base, ".xyze") {
			t.Fatalf("expected conflict-free timestamp+hash volume name, got %s", base)
		}
	}

	// Same-second collision fallback produces a distinct path.
	now := time.Date(2026, 12, 19, 12, 0, 0, 123456789, time.UTC)
	sample := []byte("collision-test")
	first := formatConflictFreeVolumeName(vaultDir, sample, now)
	if err := os.WriteFile(first, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	second := formatConflictFreeVolumeName(vaultDir, sample, now)
	if second == first || !strings.Contains(second, "123456789") {
		t.Fatalf("collision fallback failed: first=%s second=%s", first, second)
	}
	_ = os.Remove(first)

	// First search populates cache; second search hits cache with identical results.
	res1, err := searchVaultDir(vaultDir, key, "quantum cryptography", "", 10)
	if err != nil || len(res1.Matches) == 0 || res1.Matches[0].ID != r2["id"] {
		t.Fatalf("BM25 search 1 failed: %+v %v", res1, err)
	}
	res2, err := searchVaultDir(vaultDir, key, "quantum cryptography", "", 10)
	if err != nil || len(res2.Matches) != len(res1.Matches) || res2.Matches[0].ID != r2["id"] {
		t.Fatalf("cached search 2 failed: %+v %v", res2, err)
	}

	// Incremental reload when a new volume is added.
	r4 := makeRecord("codex", hash, "p4", "user", "fix bug in roadmap milestone")
	if _, _, _, err := ingestRecordsToDir(vaultDir, key, []record{r4}, 10); err != nil {
		t.Fatal(err)
	}
	res3, err := searchVaultDir(vaultDir, key, "计划 代码", "", 10)
	if err != nil || len(res3.Matches) == 0 || res3.Matches[0].ID != r4["id"] {
		t.Fatalf("bilingual expanded BM25 search failed: %+v %v", res3, err)
	}

	// O(1) cached vaultStatsDir + error path on wrong key.
	st, err := vaultStatsDir(vaultDir, key)
	if err != nil || st.Volumes != 3 || st.Total != 4 || st.BySource["codex"] != 1 {
		t.Fatalf("vaultStatsDir: %+v %v", st, err)
	}
	wrongKey := key
	wrongKey[0] ^= 0xff
	if _, err := vaultStatsDir(vaultDir, wrongKey); err == nil {
		t.Fatal("expected error for wrong key on vaultStatsDir")
	}
	// Empty query, no-match query, and removed-volume cache invalidation.
	allRes, err := searchVaultDir(vaultDir, key, "", "", 10)
	if err != nil || len(allRes.Matches) != 4 {
		t.Fatalf("empty query expected 4 matches, got %+v %v", allRes, err)
	}
	noRes, err := searchVaultDir(vaultDir, key, "!!!", "", 10)
	if err != nil || len(noRes.Matches) != 0 {
		t.Fatalf("punctuation-only query expected 0 matches, got %+v %v", noRes, err)
	}
	if err := os.Remove(vols[0]); err != nil {
		t.Fatal(err)
	}
	afterDel, err := vaultStatsDir(vaultDir, key)
	if err != nil || afterDel.Volumes != 2 {
		t.Fatalf("cache should invalidate on volume removal: %+v %v", afterDel, err)
	}
}

func TestZeroFlagMCPParseLimitAndStudioSecurityHeaders(t *testing.T) {
	o, err := parse([]string{"mcp"})
	if err != nil || o.command != "mcp" || o.key != "" || o.dir != "" {
		t.Fatalf("zero-flag mcp parse failed: %+v %v", o, err)
	}

	dir := t.TempDir()
	keyPath := filepath.Join(dir, "owner.key")
	if err := initialize(keyPath); err != nil {
		t.Fatal(err)
	}
	key, err := loadKey(keyPath)
	if err != nil {
		t.Fatal(err)
	}
	vaultDir := filepath.Join(dir, "vault")
	rows := []record{
		makeRecord("text", hash, "1", "note", "alpha roadmap item"),
		makeRecord("text", hash, "2", "note", "beta roadmap item"),
		makeRecord("text", hash, "3", "note", "gamma roadmap item"),
	}
	if _, _, _, err := ingestRecordsToDir(vaultDir, key, rows, 10); err != nil {
		t.Fatal(err)
	}

	// Verify MCP limit clamping (limit=1 returns 1 match; limit=999 clamps cleanly).
	params1, _ := json.Marshal(map[string]any{"name": "xyz_memory_search", "arguments": map[string]any{"query": "roadmap", "limit": 1}})
	resp1 := handleMCPRequest(newMCPSession(), vaultDir, key, "", mcpRequest{JSONRPC: "2.0", ID: 1, Method: "tools/call", Params: params1})
	raw1, _ := json.Marshal(resp1)
	if !strings.Contains(string(raw1), "Found 1 match(es)") {
		t.Fatalf("expected limit=1 match, got %s", raw1)
	}
	paramsBig, _ := json.Marshal(map[string]any{"name": "xyz_memory_search", "arguments": map[string]any{"query": "roadmap", "limit": 999}})
	respBig := handleMCPRequest(newMCPSession(), vaultDir, key, "", mcpRequest{JSONRPC: "2.0", ID: 2, Method: "tools/call", Params: paramsBig})
	rawBig, _ := json.Marshal(respBig)
	if !strings.Contains(string(rawBig), "Found 3 match(es)") {
		t.Fatalf("expected 3 matches on clamped limit, got %s", rawBig)
	}

	// Verify Studio HTTP security headers.
	h := newStudioHandler(vaultDir, key, "secret-token")
	req := studioTestRequest(http.MethodGet, "/?token=secret-token", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	for _, hdr := range []string{"X-Content-Type-Options", "X-Frame-Options", "Referrer-Policy", "Cache-Control", "Content-Security-Policy"} {
		if rec.Header().Get(hdr) == "" {
			t.Fatalf("missing security header %s", hdr)
		}
	}
}

func BenchmarkVaultSearchCached(b *testing.B) {
	dir := b.TempDir()
	keyPath := filepath.Join(dir, "owner.key")
	if err := initialize(keyPath); err != nil {
		b.Fatal(err)
	}
	key, err := loadKey(keyPath)
	if err != nil {
		b.Fatal(err)
	}
	vaultDir := filepath.Join(dir, "vault")
	var rows []record
	for i := 0; i < 120; i++ {
		rows = append(rows, makeRecord("chatgpt", hash, string(rune('a'+i%26))+string(rune('0'+i%10))+strings.Repeat("x", i%5), "user", "sovereign local memory roadmap cryptography sync benchmark"))
	}
	if _, _, _, err := ingestRecordsToDir(vaultDir, key, rows, 40); err != nil {
		b.Fatal(err)
	}
	// Warm cache once.
	if _, err := searchVaultDir(vaultDir, key, "cryptography", "", 10); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := searchVaultDir(vaultDir, key, "cryptography", "", 10); err != nil {
			b.Fatal(err)
		}
	}
}

func FuzzParseDirectInput(f *testing.F) {
	f.Add("chatgpt", "conversations.json", `[{"mapping":{"n1":{"message":{"author":{"role":"user"},"content":{"parts":["hello"]}}}}}]`)
	f.Add("claude", "claude.json", `{"chat_messages":[{"sender":"human","text":"hi"}]}`)
	f.Add("text", "notes.jsonl", `{"role":"user","text":"line one"}`)
	f.Fuzz(func(t *testing.T, source, filename, content string) {
		_, _ = parseDirectInput(source, filename, []byte(content))
	})
}

func FuzzRecoverKey2Of3(f *testing.F) {
	f.Add("1-"+strings.Repeat("ab", 32), "2-"+strings.Repeat("cd", 32))
	f.Add("bad", "1-00")
	f.Fuzz(func(t *testing.T, s1, s2 string) {
		_, _ = recoverKey2Of3(s1, s2)
	})
}

func FuzzHandleMCPRequest(f *testing.F) {
	f.Add(`{"jsonrpc":"2.0","id":1,"method":"initialize"}`)
	f.Add(`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`)
	f.Add(`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"xyz_memory_stats","arguments":{}}}`)
	dir := f.TempDir()
	var key [32]byte
	key[0] = 7
	f.Fuzz(func(t *testing.T, line string) {
		var out bytes.Buffer
		_ = serveMCP(dir, key, "", strings.NewReader(line+"\n"), &out)
	})
}
