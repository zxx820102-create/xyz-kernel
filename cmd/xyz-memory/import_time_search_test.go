package main

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// 6 月的对话今天才导入：按 6 月找得到，按今天找不到；结果带原来的时间、标题；看前后文能接上同一段。
func TestSearchUsesRecordTimeNotImportTime(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "vault")
	key := [32]byte{5}
	rows, err := parseDirectInput("text", "conversations.json", chatgptFixture(t))
	if err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := ingestRecordsToDir(dir, key, rows, maxRecords); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)
	win := func(month string) searchOpts {
		lo, hi, err := parseDateWindow("", "", month, time.UTC, now)
		if err != nil {
			t.Fatal(err)
		}
		return searchOpts{Query: "搬家", Limit: 50, Context: 200, From: lo, To: hi}
	}
	res, err := searchVaultContext(dir, key, win("2026-06"))
	if err != nil || len(res.Matches) != 1 || res.Matches[0].Time != "2026-06-15T08:30:00Z" {
		t.Fatalf("--month 2026-06: %+v %v", res, err)
	}
	raw, _ := json.Marshal(res.Matches[0])
	if !strings.Contains(string(raw), `"title":"搬家清单"`) || !strings.Contains(string(raw), `"conv":"conv-aaa-111"`) {
		t.Fatalf("hit lacks its title/conversation: %s", raw)
	}
	if res, err := searchVaultContext(dir, key, win("2026-12")); err != nil || len(res.Matches) != 0 {
		t.Fatalf("a June chat must not show up in December: %+v %v", res, err)
	}
	// 看这段对话前后：命中的那句旁边接得上同一段里的下一句。
	around, err := searchVaultContext(dir, key, searchOpts{Around: rows[0]["id"], K: 3})
	if err != nil {
		t.Fatal(err)
	}
	var seen []string
	for _, m := range around.Matches {
		seen = append(seen, m.Text)
	}
	if !strings.Contains(strings.Join(seen, "|"), "提前两周") {
		t.Fatalf("around lost the reply: %v", seen)
	}
}
