package main

import (
	"path/filepath"
	"strings"
	"testing"
)

// The page shows 《要不要换工作》 next to an entry, so looking for that name has
// to find the conversation, though no sentence in it says the words.
func TestSearchFindsAConversationByItsTitle(t *testing.T) {
	dir, key := filepath.Join(t.TempDir(), "vault"), [32]byte{4}
	first := makeRecord("chatgpt", zeroSHA, "a", "user", "领导又画饼了，想走")
	second := makeRecord("chatgpt", zeroSHA, "b", "assistant", "先把简历更新一下")
	first["title"], second["title"] = "要不要换工作", "要不要换工作"
	other := makeRecord("text", zeroSHA, "c", "note", "要不要带伞")
	if _, _, _, err := ingestRecordsToDir(dir, key, []record{first, second, other}, 100); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{"换工作", "要不要换工作"} {
		res, err := searchVaultContext(dir, key, searchOpts{Query: q})
		if err != nil || len(res.Matches) == 0 || res.Matches[0].ID != first["id"] || res.Matched < 1 {
			t.Errorf("Studio %s: %+v %v", q, res.Matches, err)
		}
		if out := mcpSearchText(t, dir, key, q, 10); strings.Index(out, "画饼") < 0 || strings.Count(out, "- [") > 2 || strings.Contains(out, mcpZeroHint) {
			t.Errorf("AI %s: one entry stands for the conversation:\n%s", q, out)
		}
	}
	if res, _ := searchVaultContext(dir, key, searchOpts{Query: "换工作", Source: "text"}); len(res.Matches) != 0 {
		t.Errorf("a source the person picked stays exactly that: %+v", res.Matches)
	}
}

// Titles come from imported chats: they may add to a list, never take it over.
func TestTitlesTakeAtMostAThird(t *testing.T) {
	dir, key := filepath.Join(t.TempDir(), "vault"), [32]byte{4}
	rows := []record{makeRecord("text", zeroSHA, "real", "note", "换工作的事先放一放")}
	for i, name := range []string{"换工作甲", "换工作乙", "换工作丙", "换工作丁"} {
		r := makeRecord("chatgpt", zeroSHA, string(rune('a'+i)), "user", "无关的话"+name[len(name)-3:])
		r["title"] = name
		rows = append(rows, r)
	}
	if _, _, _, err := ingestRecordsToDir(dir, key, rows, 100); err != nil {
		t.Fatal(err)
	}
	for limit, most := range map[int]int{1: 0, 3: 1, 10: 3} {
		out := mcpSearchText(t, dir, key, "换工作", limit)
		if !strings.Contains(out, "先放一放") || strings.Count(out, "无关的话") > most {
			t.Errorf("limit %d:\n%s", limit, out)
		}
	}
}
