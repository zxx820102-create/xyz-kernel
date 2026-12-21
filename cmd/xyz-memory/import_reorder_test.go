package main

import (
	"encoding/json"
	"path/filepath"
	"slices"
	"testing"
)

// 旧版导入的记录没有时间、次序是随机节点 ID 的次序。重导补上时间之后，
// 「看前后」要按对话先后给，和新导入的一样，不能还按旧卷里的乱序。
func TestAroundFollowsTimeAfterBackfill(t *testing.T) {
	msg := func(role, text string, ct float64) map[string]any {
		return map[string]any{"message": map[string]any{
			"author": map[string]any{"role": role}, "create_time": ct,
			"content": map[string]any{"parts": []any{text}},
		}}
	}
	base := 1781510400.0
	raw, _ := json.Marshal([]any{map[string]any{
		"title": "旧版乱序", "conversation_id": "conv-old-1",
		"mapping": map[string]any{
			"q1": msg("user", "第一问", base),
			"a1": msg("assistant", "第一答", base+20),
			"q2": msg("user", "第二问", base+60),
			"a2": msg("assistant", "第二答", base+80),
		},
	}})
	rows, err := parseDirectInput("chatgpt", "conversations.json", raw)
	if err != nil || len(rows) != 4 {
		t.Fatalf("parse: %d %v", len(rows), err)
	}
	dir := filepath.Join(t.TempDir(), "vault")
	key := [32]byte{21}
	old := stripOptional(rows)
	// 旧版按随机节点 ID 排，这里让它排成：第二答、第一问、第二问、第一答。
	scrambled := []record{old[3], old[0], old[2], old[1]}
	if _, _, _, err := ingestRecordsToDir(dir, key, scrambled, maxRecords); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := ingestRecordsToDir(dir, key, rows, maxRecords); err != nil {
		t.Fatal(err)
	}
	res, err := searchVaultContext(dir, key, searchOpts{Around: rows[0]["id"], K: 5})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, m := range res.Matches {
		got = append(got, m.Text)
	}
	if want := []string{"第一问", "第一答", "第二问", "第二答"}; !slices.Equal(got, want) {
		t.Fatalf("around after backfill: got %v want %v", got, want)
	}
}
