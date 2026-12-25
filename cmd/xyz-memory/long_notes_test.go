package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"
)

// diary is a long file: n dated sections, one of them holding what is looked for.
func diary(n int, edit string) string {
	var b strings.Builder
	for i := 0; i < n; i++ {
		b.WriteString("## 第" + strings.Repeat("一", i%7+1) + "天" + string(rune('甲'+i)) + "\n" + strings.Repeat("今天照常上班，没有什么特别的事。", 40) + string(rune('甲'+i)) + "\n\n")
		if i == n/2 {
			b.WriteString(edit + "\n\n")
		}
	}
	return b.String()
}

// A year of diary used to be dropped without a word (over 512 KB) or kept as one
// entry that matched every search. It is many entries, nothing lost, and an
// edited copy adds only what changed.
func TestLongFileBecomesManyEntries(t *testing.T) {
	text := diary(400, "保险箱的钥匙放在外婆那里")
	if len(text) <= maxText {
		t.Fatalf("the test needs a file over the old limit, got %d bytes", len(text))
	}
	rows, err := parseDirectInput("", "日记.md", []byte(text))
	if err != nil {
		t.Fatal(err)
	}
	var all strings.Builder
	for _, r := range rows {
		if n := utf8.RuneCountInString(r["text"]); n > partMax+10 || !r.valid() || r["title"] != "日记.md" {
			t.Fatalf("part of %d characters, title %q, valid %v", n, r["title"], r.valid())
		}
		all.WriteString(r["text"])
	}
	squeeze := func(s string) string { return strings.Join(strings.Fields(s), "") }
	if squeeze(all.String()) != squeeze(text) {
		t.Fatal("something was lost or added on the way")
	}
	dir, key := filepath.Join(t.TempDir(), "vault"), [32]byte{3}
	if _, _, _, err := ingestRecordsToDir(dir, key, rows, maxRecords); err != nil {
		t.Fatal(err)
	}
	res, err := searchVaultDir(dir, key, "外婆 钥匙", "", 10)
	if err != nil || len(res.Matches) != 1 || !strings.Contains(res.Matches[0].Text, "放在外婆那里") {
		t.Fatalf("want the one part that says it: %d, %v", len(res.Matches), err)
	}
	edited, err := parseDirectInput("", "日记.md", []byte(diary(400, "保险箱的钥匙拿回来了")))
	if err != nil {
		t.Fatal(err)
	}
	added, skipped, _, err := ingestRecordsToDir(dir, key, edited, maxRecords)
	if err != nil || added > 2 || skipped < len(edited)-2 {
		t.Errorf("an edited copy added %d and skipped %d of %d", added, skipped, len(edited))
	}
}

// One paragraph without a single break is cut at sentence ends, never inside a
// character; a short file stays one entry with the ID it always had.
func TestSplitEdges(t *testing.T) {
	wall := strings.Repeat("这是没有换行的一大段话。", 1000)
	parts := splitText(wall)
	if len(parts) < 4 || strings.Join(parts, "") != wall {
		t.Fatalf("%d parts", len(parts))
	}
	for _, p := range parts {
		if !strings.HasSuffix(p, "。") {
			t.Errorf("cut in the middle of a sentence: …%s", string([]rune(p)[utf8.RuneCountInString(p)-6:]))
		}
	}
	if parts := splitText(strings.Repeat("字", 7001)); strings.Join(parts, "") != strings.Repeat("字", 7001) {
		t.Error("a wall of characters lost some")
	}
	rows, err := parseDirectInput("", "a.md", []byte("短短一句"))
	if err != nil || len(rows) != 1 || rows[0]["id"] != makeRecord("text", "", "file:a.md", "note", "短短一句")["id"] {
		t.Errorf("a short file must stay as it was: %v %v", rows, err)
	}
}

// import-folder says what it left out: an empty file, a folder inside.
func TestImportFolderSaysWhatItLeftOut(t *testing.T) {
	src := t.TempDir()
	for name, text := range map[string]string{"a.md": "有字的一篇", "空的.md": "  \n"} {
		if err := os.WriteFile(filepath.Join(src, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(src, "2024"), 0o700); err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	if err := importFolderToDir(vaultRef{dir: filepath.Join(t.TempDir(), "vault")}, src, "", [32]byte{3}, &out); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"files=1 added=1", "没存：空的.md", "还有 1 个文件夹，没有进去"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("missing %q in:\n%s", want, out.String())
		}
	}
}
