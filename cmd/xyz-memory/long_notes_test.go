package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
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
	// Changed in the middle, or with a new day on top: only the parts around it are new.
	for name, text := range map[string]string{
		"middle": diary(400, "保险箱的钥匙拿回来了"),
		"top":    "## 新的一天\n" + strings.Repeat("今天写在最前面。", 60) + "\n\n" + text,
	} {
		edited, err := parseDirectInput("", "日记.md", []byte(text))
		if err != nil {
			t.Fatal(err)
		}
		added, skipped, _, err := ingestRecordsToDir(dir, key, edited, maxRecords)
		if err != nil || added == 0 || added > 4 || skipped < len(edited)-4 {
			t.Errorf("%s: added %d and skipped %d of %d", name, added, skipped, len(edited))
		}
	}
}

// Without headings and blank lines at regular places the cuts still find each
// other again after an insertion, and a part is neither tiny nor huge.
func TestCutsDependOnTheTextAroundThem(t *testing.T) {
	var b strings.Builder
	for i := 0; i < 300; i++ {
		b.WriteString(strings.Repeat("第"+string(rune('甲'+i))+"段说的事。", 5+i*7%40) + "\n\n")
	}
	before, after := splitText(b.String()), splitText("今天新加的一小段。\n\n"+b.String())
	same := map[string]bool{}
	total := 0
	for i, p := range before {
		same[p] = true
		n := utf8.RuneCountInString(p)
		total += n
		if n > partMax || (n < partMin && i < len(before)-1) {
			t.Errorf("a part of %d characters", n)
		}
	}
	fresh := 0
	for _, p := range after {
		if !same[p] {
			fresh++
		}
	}
	if fresh > 3 || total/len(before) < 600 {
		t.Errorf("%d of %d parts are new after one line on top; %d characters on average", fresh, len(after), total/len(before))
	}
}

func TestSplitKeepsIndentation(t *testing.T) {
	code := "```python\n" + strings.Repeat("def f(x):\n    if x:\n        return 1\n\n    return 0\n\n", 200) + "```"
	want := strings.ReplaceAll(code, "\r\n", "\n")
	if got := strings.Join(splitText(code), "\n\n"); got != want {
		t.Fatalf("the code changed: %d characters became %d", len(want), len(got))
	}
}

// An older version kept a long file (up to 512 KB) as one entry. Dropping it in
// again must not store it a second time in parts, and once forgotten it must
// not come back in parts.
func TestLongFileAnOlderVersionKeptWhole(t *testing.T) {
	text := diary(40, "保险箱的钥匙放在外婆那里")
	whole := makeRecord("text", zeroSHA, "file:日记.md", "note", strings.TrimSpace(text))
	for name, forgotten := range map[string]bool{"kept": false, "forgotten": true} {
		dir, key := filepath.Join(t.TempDir(), "vault"), [32]byte{3}
		if _, _, _, err := ingestRecordsToDir(dir, key, []record{whole}, 100); err != nil {
			t.Fatal(err)
		}
		if forgotten {
			if n, err := forgetRecord(dir, key, whole["id"]); n != 1 || err != nil {
				t.Fatal(n, err)
			}
		}
		seats := seatIndex{}
		rows, err := parseDirectInput("", "日记.md", []byte(text), seats)
		if err != nil || len(rows) < 3 {
			t.Fatal(len(rows), err)
		}
		res, err := ingestRecords(dir, key, rows, maxRecords, false, seats)
		if err != nil || res.Added != 0 || res.Skipped != len(rows) || (res.Blocked == len(rows)) != forgotten {
			t.Errorf("%s: %+v %v", name, res, err)
		}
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

// A short file says which file it was, like the parts of a long one; a note
// typed by hand was no file. The ID stays what older versions gave it, and the
// day it was saved stays too when the name is added later.
func TestShortFileKeepsItsName(t *testing.T) {
	rows, err := parseDirectInput("", `C:\资料\旧记事本.txt`, []byte("修空调的师傅姓方"))
	if err != nil || len(rows) != 1 || rows[0]["title"] != "旧记事本.txt" {
		t.Fatal(rows, err)
	}
	old := makeRecord("text", zeroSHA, `file:C:\资料\旧记事本.txt`, "note", "修空调的师傅姓方")
	if rows[0]["id"] != old["id"] {
		t.Error("the name changed the ID")
	}
	if typed, err := parseDirectInput("text", typedNote, []byte("买牛奶")); err != nil || typed[0]["title"] != "" {
		t.Error(typed, err)
	}
	dir, key := filepath.Join(t.TempDir(), "vault"), [32]byte{4}
	raw, err := encodeRows([]record{old})
	if err != nil || os.MkdirAll(dir, 0o700) != nil || seal(filepath.Join(dir, "vol-20260403T010203Z-abcd1234.xyze"), key, raw) != nil {
		t.Fatal(err)
	}
	res, err := ingestRecords(dir, key, rows, maxRecords, false)
	if err != nil || res.Added != 0 || res.Enriched != 1 {
		t.Fatalf("%+v %v", res, err)
	}
	snap, err := defaultVaultCache.snapshot(dir, key)
	if err != nil {
		t.Fatal(err)
	}
	if at, ok := snap.timeOf(old["id"]); !ok || at.Format(time.DateOnly) != "2026-04-03" || snap.byID[old["id"]]["title"] == "" {
		t.Errorf("saved on %v, titled %q", at, snap.byID[old["id"]]["title"])
	}
}
