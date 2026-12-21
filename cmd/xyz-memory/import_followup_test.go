package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// 老用户的旧记录（无时间）+ 命令行重导同一个 zip：要说清补了几条，不能只印 added=0。
func TestImportFolderReportsBackfill(t *testing.T) {
	kp, dir, _, err := prepareStartPaths(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	key, err := loadKey(kp)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := parseDirectInput("chatgpt", "conversations.json", chatgptFixture(t))
	if err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := ingestRecordsToDir(dir, key, stripOptional(rows), maxRecords); err != nil {
		t.Fatal(err)
	}
	src := t.TempDir()
	if err := os.WriteFile(filepath.Join(src, "conversations.json"), chatgptFixture(t), 0o600); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	args := []string{"import-folder", "--key", kp, "--dir", dir, "--from", src, "--source", "chatgpt"}
	if err := run(args, bytes.NewReader(nil), &out, false, false); err != nil || !strings.Contains(out.String(), "added=0") || !strings.Contains(out.String(), "enriched=3") {
		t.Fatalf("first re-import: %v %q (want added=0 and enriched=3)", err, out.String())
	}
	out.Reset()
	if err := run(args, bytes.NewReader(nil), &out, false, false); err != nil || strings.Contains(out.String(), "enriched=3") || !strings.Contains(out.String(), "skipped=3") {
		t.Fatalf("second re-import must add nothing new: %v %q", err, out.String())
	}
}

// 同一个人隔几个月再导一份新导出（多了一段新对话）：旧的记录内容没变，只是原件摘要不同，
// 不能因此整次导入失败，只该新增新对话。
func TestNewerExportOfSameChatsOnlyAddsTheNew(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "vault")
	key := [32]byte{2}
	old, err := parseDirectInput("chatgpt", "conversations.json", chatgptFixture(t))
	if err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := ingestRecordsToDir(dir, key, old, maxRecords); err != nil {
		t.Fatal(err)
	}
	newer := append(chatgptFixture(t)[:len(chatgptFixture(t))-1:len(chatgptFixture(t))-1], []byte(`,{"title":"新的一段","id":"c-new","mapping":{"q":{"message":{"author":{"role":"user"},"create_time":1790000000,"content":{"parts":["隔了几个月新问的一句"]}}}}}]`)...)
	rows, err := parseDirectInput("chatgpt", "conversations.json", newer)
	if err != nil || len(rows) != 4 {
		t.Fatalf("newer export parse: %d %v", len(rows), err)
	}
	st, err := ingestRecords(dir, key, rows, maxRecords, false)
	if err != nil || st.Added != 1 || st.Skipped != 3 {
		t.Fatalf("newer export: %+v %v (want added=1 skipped=3, no conflict)", st, err)
	}
}

// 给人复制粘贴的命令里不能带 <尖括号>：shell 会把它当成重定向。
func TestTooBigMessageCommandIsPasteable(t *testing.T) {
	msg := tooBigMessage(filepath.Join(t.TempDir(), "xyz-memory", "vault"))
	for _, line := range strings.Split(msg, "\n") {
		if strings.HasPrefix(line, "xyz-memory import-folder") && strings.ContainsAny(line, "<>") {
			t.Fatalf("the command to paste has angle brackets: %q", line)
		}
	}
	if !strings.Contains(msg, "import-folder") {
		t.Fatal("the message must name the command")
	}
}
