package main

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func mcpSearchText(t *testing.T, dir string, key [32]byte, query string, limit int) string {
	t.Helper()
	resp := dispatchMCPToolCall(newMCPSession(), dir, key, "", 1, "xyz_memory_search", query, "", limit, "", "", "")
	res, ok := resp.Result.(map[string]any)
	if !ok {
		t.Fatalf("no result: %+v", resp)
	}
	return res["content"].([]map[string]string)[0]["text"]
}

// Two statements that disagree and carry no cue about which came first: without
// a time on each entry the AI cannot tell which one is current.
func TestMCPSearchSaysWhenEachEntryIsFrom(t *testing.T) {
	old := searchLoc
	searchLoc = time.FixedZone("UTC+8", 8*3600)
	t.Cleanup(func() { searchLoc = old })
	dir, key := filepath.Join(t.TempDir(), "vault"), [32]byte{7}
	at := func(s string) time.Time {
		v, err := time.Parse(timeLayout, s)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	rows := []record{
		withMeta(makeRecord("chatgpt", zeroSHA, "a", "user", "周会定在周一上午"), at("2026-02-03T01:02:03Z"), "", ""),
		withMeta(makeRecord("chatgpt", zeroSHA, "b", "user", "周会定在周四下午"), at("2026-04-05T20:07:09Z"), "", ""),
		makeRecord("text", zeroSHA, "c", "note", "周会的茶点我来带"),
	}
	if _, _, _, err := ingestRecordsToDir(dir, key, rows, 100); err != nil {
		t.Fatal(err)
	}
	out := mcpSearchText(t, dir, key, "周会", 10)
	for _, want := range []string{
		"written 2026-02-03 09:02:03] 周会定在周一上午",
		"written 2026-04-06 04:07:09] 周会定在周四下午",
		"saved " + time.Now().In(searchLoc).Format("2006-01-02"),
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
}

func TestMCPSearchIsHonestAboutZeroAndLimit(t *testing.T) {
	dir, key := filepath.Join(t.TempDir(), "vault"), [32]byte{7}
	if out := mcpSearchText(t, dir, key, "番茄", 10); !strings.Contains(out, mcpEmptyHint) || strings.Contains(out, mcpZeroHint) {
		t.Errorf("an empty vault must say so, not ask for another search:\n%s", out)
	}
	var rows []record
	for i := range 5 {
		rows = append(rows, makeRecord("text", zeroSHA, fmt.Sprint(i), "note", fmt.Sprintf("第%d次 番茄 笔记", i)))
	}
	if _, _, _, err := ingestRecordsToDir(dir, key, rows, 100); err != nil {
		t.Fatal(err)
	}
	if out := mcpSearchText(t, dir, key, "大理", 10); !strings.Contains(out, mcpZeroHint) {
		t.Errorf("0 matches must not read as never said:\n%s", out)
	}
	if out := mcpSearchText(t, dir, key, "番茄", 3); !strings.Contains(out, mcpLimitHint) {
		t.Errorf("a full page must say more may match:\n%s", out)
	}
	if out := mcpSearchText(t, dir, key, "番茄", 10); strings.Contains(out, mcpLimitHint) || strings.Contains(out, mcpZeroHint) {
		t.Errorf("5 of 5 shown needs no hint:\n%s", out)
	}
}

// The AI has no write tool, so it must be told not to claim it remembered, and
// how the person can keep something themselves.
func TestMCPInitializeTellsTheAIHowToUseThisMemory(t *testing.T) {
	resp := handleMCPRequest(newMCPSession(), t.TempDir(), [32]byte{}, "", mcpRequest{ID: 1, Method: "initialize"})
	got, _ := resp.Result.(map[string]any)["instructions"].(string)
	for _, want := range []string{"synonyms", "cannot write", "xyz-memory remember", "later one is current"} {
		if !strings.Contains(got, want) {
			t.Errorf("instructions lack %q: %s", want, got)
		}
	}
}

// Every tool only reads. Unmarked, a client must assume it may be destructive.
func TestEveryMCPToolSaysItOnlyReads(t *testing.T) {
	t.Setenv("XYZ_MCP_ALLOW_FORGET", "1")
	t.Setenv("XYZ_MCP_AUDIT_LOG", filepath.Join(t.TempDir(), "audit.log"))
	resp := handleMCPRequest(newMCPSession(), t.TempDir(), [32]byte{}, "cosmos.xyz", mcpRequest{ID: 1, Method: "tools/list"})
	tools := resp.Result.(map[string]any)["tools"].([]map[string]any)
	if len(tools) != 5 {
		t.Fatalf("want all 5 tools listed, got %d", len(tools))
	}
	for _, tool := range tools {
		if a, _ := tool["annotations"].(map[string]bool); !a["readOnlyHint"] || a["destructiveHint"] {
			t.Errorf("%v is not marked read-only: %v", tool["name"], a)
		}
	}
}
