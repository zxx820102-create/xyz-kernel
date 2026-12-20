package main

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func newMCPLimitVault(t *testing.T, n int) (string, [32]byte) {
	t.Helper()
	kp, dir, _, err := prepareStartPaths(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	key, err := loadKey(kp)
	if err != nil {
		t.Fatal(err)
	}
	rows := []record{makeRecord("text", hash, "mom", "note", "妈妈说天冷了多穿一件")}
	for i := 1; i <= n; i++ {
		rows = append(rows, makeRecord("text", hash, fmt.Sprint(i), "note", fmt.Sprintf("fake-note-%d val-%d", i, i*7)))
	}
	if _, _, _, err := ingestRecordsToDir(dir, key, rows, maxRecords); err != nil {
		t.Fatal(err)
	}
	return dir, key
}

func mcpSearchCall(s *mcpSession, dir string, key [32]byte, query string, limit int) (text string, refused bool) {
	params, _ := json.Marshal(map[string]any{"name": "xyz_memory_search", "arguments": map[string]any{"query": query, "limit": limit}})
	resp := handleMCPRequest(s, dir, key, "", mcpRequest{JSONRPC: "2.0", ID: 1, Method: "tools/call", Params: params})
	res, _ := resp.Result.(map[string]any)
	content, _ := res["content"].([]map[string]string)
	if resp.Error != nil || len(content) != 1 {
		return fmt.Sprint(resp.Error), true
	}
	return content[0]["text"], res["isError"] == true
}

func TestMCPSearchRejectsShortQuery(t *testing.T) {
	dir, key := newMCPLimitVault(t, 3)
	s := newMCPSession()
	for _, q := range []string{"", "   ", "0", "妈", " 妈 "} {
		text, refused := mcpSearchCall(s, dir, key, q, 50)
		if !refused || !strings.Contains(text, "至少") || strings.Contains(text, "fake-note") || strings.Contains(text, "妈妈说") {
			t.Fatalf("query %q not refused with an explanation: %s", q, text)
		}
	}
	if text, refused := mcpSearchCall(s, dir, key, "妈妈", 0); refused || !strings.Contains(text, "妈妈说天冷了多穿一件") {
		t.Fatalf("two-character Chinese query refused: %s", text)
	}
}

func TestMCPSearchPerCallCap(t *testing.T) {
	dir, key := newMCPLimitVault(t, 30)
	for _, limit := range []int{0, 11, 50, 999} {
		text, refused := mcpSearchCall(newMCPSession(), dir, key, "fake-note", limit)
		if refused || strings.Count(text, "\n- [") > mcpSearchMaxPerCall || !strings.Contains(text, "Found 10 match(es)") {
			t.Fatalf("limit %d not capped at %d: %s", limit, mcpSearchMaxPerCall, text)
		}
	}
}

func TestMCPSearchSessionCap(t *testing.T) {
	dir, key := newMCPLimitVault(t, 30)
	s := newMCPSession()
	first, refused := mcpSearchCall(s, dir, key, "fake-note", 10)
	if refused {
		t.Fatal(first)
	}
	s.maxDistinct = len(s.seen)
	if again, refused := mcpSearchCall(s, dir, key, "fake-note", 10); refused || again != first {
		t.Fatal("repeating a search used up the session budget")
	}
	text, refused := mcpSearchCall(s, dir, key, "妈妈", 10)
	if !refused || !strings.Contains(text, "Studio") || strings.Contains(text, "妈妈说") {
		t.Fatalf("over-budget search not refused: %s", text)
	}
	if text, refused := mcpSearchCall(newMCPSession(), dir, key, "妈妈", 10); refused {
		t.Fatalf("a new session should start with a fresh budget: %s", text)
	}
}

// Replays the 12-21 enumeration (empty query, then "0".."9", then every
// two-digit query) against one stdio session: it can no longer pull the vault.
func TestMCPSearchEnumerationBounded(t *testing.T) {
	dir, key := newMCPLimitVault(t, 120)
	t.Setenv("XYZ_MCP_ALLOW_FORGET", "")
	queries := []string{""}
	for i := 0; i < 100; i++ {
		queries = append(queries, fmt.Sprint(i))
	}
	var in strings.Builder
	for i, q := range queries {
		fmt.Fprintf(&in, `{"jsonrpc":"2.0","id":%d,"method":"tools/call","params":{"name":"xyz_memory_search","arguments":{"query":%q,"limit":50}}}`+"\n", i+1, q)
	}
	var out strings.Builder
	if err := serveMCP(dir, key, "", strings.NewReader(in.String()), &out); err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, line := range strings.Split(strings.ReplaceAll(out.String(), `\n`, "\n"), "\n") {
		if i := strings.Index(line, "fake-note-"); i >= 0 {
			seen[strings.Fields(line[i:])[0]] = true
		}
	}
	if len(seen) == 0 || len(seen) > mcpSessionMaxDistinct || !strings.Contains(out.String(), "Studio") {
		t.Fatalf("session returned %d distinct notes (cap %d)", len(seen), mcpSessionMaxDistinct)
	}
}
