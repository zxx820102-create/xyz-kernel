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
