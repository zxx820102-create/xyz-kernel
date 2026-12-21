package main

import (
	"path/filepath"
	"strings"
	"testing"
)

func renamedFixture(t *testing.T, newTitle string) []byte {
	t.Helper()
	return []byte(strings.Replace(string(chatgptFixture(t)), "搬家清单", newTitle, 1))
}

// 在平台上改了对话名再导出：标题不同不算冲突，整次导入不能失败；留先入库的标题，正文一条不丢。
func TestRenamedConversationIsNotAConflict(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "vault")
	key := [32]byte{11}
	first, err := parseDirectInput("chatgpt", "conversations.json", chatgptFixture(t))
	if err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := ingestRecordsToDir(dir, key, first, maxRecords); err != nil {
		t.Fatal(err)
	}
	renamed, err := parseDirectInput("chatgpt", "conversations.json", renamedFixture(t, "新家清单"))
	if err != nil {
		t.Fatal(err)
	}
	added, skipped, _, err := ingestRecordsToDir(dir, key, renamed, maxRecords)
	if err != nil || added != 0 || skipped != 3 {
		t.Fatalf("renamed export: added=%d skipped=%d err=%v", added, skipped, err)
	}
	byID, _, _, err := loadAllVolumeRecords(dir, key)
	if err != nil || len(byID) != 3 {
		t.Fatalf("vault after rename: n=%d err=%v", len(byID), err)
	}
	if got := byText(first, "订搬家公司")["id"]; byID[got]["title"] != "搬家清单" {
		t.Fatalf("title should stay the first one, got %q", byID[got]["title"])
	}
}

// 同一个文件夹里放了新旧两份导出（标题不同）：一次导入也不能整个失败。
func TestTwoExportsWithDifferentTitlesInOneImport(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "vault")
	a, _ := parseDirectInput("chatgpt", "a.json", chatgptFixture(t))
	b, _ := parseDirectInput("chatgpt", "b.json", renamedFixture(t, "新家清单"))
	added, _, _, err := ingestRecordsToDir(dir, [32]byte{12}, append(a, b...), maxRecords)
	if err != nil || added != 3 {
		t.Fatalf("two exports in one import: added=%d err=%v", added, err)
	}
}

// 合并规则：标题和来源哈希留先入库的那份；时间、正文不同仍是冲突。
func TestMergeRecordsKeepsFirstTitleAndHash(t *testing.T) {
	a := makeRecord("chatgpt", strings.Repeat("a", 64), "cg:0:n", "user", "原文")
	a["title"] = "旧名"
	b := makeRecord("chatgpt", strings.Repeat("b", 64), "cg:0:n", "user", "原文")
	b["title"] = "新名"
	m, ok := mergeRecords(a, b)
	if !ok || m["title"] != "旧名" || m["source_sha256"] != a["source_sha256"] {
		t.Fatalf("merge: ok=%v title=%q hash=%q", ok, m["title"], m["source_sha256"])
	}
	b["time"], a["time"] = "2026-06-15T08:30:00Z", "2026-06-16T08:30:00Z"
	if _, ok := mergeRecords(a, b); ok {
		t.Fatal("different time must still conflict")
	}
}

// 真遇到冲突时，报错要说清怎么办（中英都有），不能只丢一句英文。
func TestConflictMessageSaysWhatToDo(t *testing.T) {
	msg := errDirConflict.Error()
	for _, want := range []string{"怎么办", "What to do"} {
		if !strings.Contains(msg, want) {
			t.Fatalf("conflict message lacks %q: %s", want, msg)
		}
	}
}
