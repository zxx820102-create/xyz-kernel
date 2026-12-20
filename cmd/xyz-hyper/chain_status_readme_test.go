package main

import (
	"encoding/json"
	"strings"
	"testing"
)

// PIT-Z1220-17: the first-screen reading is a dated snapshot. Lead with its
// time, say what the percentage means, and name the refresh command.
func TestChainStatusReadmeDatedSnapshot(t *testing.T) {
	statusFixture(t)
	statusRun(t)
	for name, want := range map[string][]string{
		"README.zh-CN.md": {
			"截至 2026-12-19 14:00:00 UTC+8 的读数，不会自己更新：从起点走通 2/4 步（50.0%）",
			"这个百分比只表示连通程度，不表示搞懂或证实了多少。",
			"`make cosmos-status`",
		},
		"README.md": {
			"Reading as of 2026-12-19 14:00:00 UTC+8 (it does not update itself): 2/4 steps reachable (50.0%)",
			"The percentage only measures connectivity, not how much is understood or proven.",
			"`make cosmos-status`",
		},
	} {
		doc := statusGet(t, name)
		for _, s := range want {
			if !strings.Contains(doc, s) {
				t.Errorf("%s lacks %q", name, s)
			}
		}
		if strings.Count(doc, "2026-12-19 14:00:00") != 1 {
			t.Errorf("%s repeats or drops the reading time", name)
		}
	}
}

// The committed README blocks must be exactly what the renderer would write
// for the committed docs/cosmos-status.json, so hand edits cannot drift.
func TestRepoReadmeCosmosBlockMatchesStatus(t *testing.T) {
	var s cosmosStatus
	if err := json.Unmarshal([]byte(readRepoFile(t, "docs/cosmos-status.json")), &s); err != nil {
		t.Fatal(err)
	}
	for name, english := range map[string]bool{"README.md": true, "README.zh-CN.md": false} {
		_, rest, _ := strings.Cut(readRepoFile(t, name), cosmosBegin)
		block, _, ok := strings.Cut(rest, cosmosEnd)
		if !ok || block != "\n"+s.readme(english)+"\n" {
			t.Errorf("%s cosmos-status block differs from docs/cosmos-status.json; rerun make cosmos-status", name)
		}
	}
}
