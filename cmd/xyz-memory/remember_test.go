package main

import (
	"bytes"
	"errors"
	"path/filepath"
	"strings"
	"testing"
)

// PIT-Z1220-15: one command records one note, through the Studio note path.
func TestRememberOneNote(t *testing.T) {
	home := t.TempDir()
	for _, name := range []string{"HOME", "XDG_CONFIG_HOME", "AppData", "USERPROFILE"} {
		t.Setenv(name, home)
	}
	text := "今天想清楚了一件事：先把字记下来"
	out, err := runOut(t, "remember", text)
	if err != nil || !strings.HasPrefix(out, "已记下 1 条") || strings.Contains(out, text) {
		t.Fatalf("remember: %v %q", err, out)
	}
	kp, dir, _, err := prepareStartPaths("")
	if err != nil || !strings.HasPrefix(kp, home) {
		t.Fatalf("default vault must stay in the test home: %v %s", err, kp)
	}
	key, err := loadKey(kp)
	if err != nil {
		t.Fatal(err)
	}
	// The Studio note box posts {source:"text", filename:"note.md"} to /api/import.
	want, err := parseDirectInput("text", "note.md", []byte(text))
	if err != nil || len(want) != 1 || !strings.Contains(out, want[0]["id"]) {
		t.Fatalf("CLI record should match the Studio note record: %v %q", err, out)
	}
	if added, skipped, _, err := ingestRecordsToDir(dir, key, want, maxRecords); err != nil || added != 0 || skipped != 1 {
		t.Fatalf("Studio path should see the CLI note as a duplicate: %d %d %v", added, skipped, err)
	}
	if out, err = runOut(t, "add", text); err != nil || !strings.Contains(out, "已经记过") {
		t.Fatalf("add alias duplicate: %v %q", err, out)
	}
	if stats, err := vaultStatsDir(dir, key); err != nil || stats.Total != 1 {
		t.Fatalf("want one record, got %d: %v", stats.Total, err)
	}

	k2, d2 := filepath.Join(t.TempDir(), "k"), filepath.Join(t.TempDir(), "v")
	if _, err := runOut(t, "init-key", "--key", k2); err != nil {
		t.Fatal(err)
	}
	if out, err = runOut(t, "remember", "--key", k2, "--dir", d2, "--", "--不是参数", "两个词"); err != nil || !strings.HasPrefix(out, "已记下 1 条") {
		t.Fatalf("explicit vault: %v %q", err, out)
	}
	var stdinOut bytes.Buffer
	if err := run([]string{"remember", "--key", k2, "--dir", d2, "-"}, strings.NewReader("从标准输入来的一段\n"), &stdinOut, false, false); err != nil || !strings.HasPrefix(stdinOut.String(), "已记下 1 条") {
		t.Fatalf("stdin: %v %q", err, stdinOut.String())
	}
	key2, _ := loadKey(k2)
	snap, err := defaultVaultCache.snapshot(d2, key2)
	if err != nil || len(snap.byID) != 2 {
		t.Fatalf("explicit vault rows: %v", err)
	}
	texts := map[string]bool{}
	for _, r := range snap.byID {
		texts[r["text"]] = true
	}
	if !texts["--不是参数 两个词"] || !texts["从标准输入来的一段"] {
		t.Fatalf("stored texts %v", texts)
	}

	for _, args := range [][]string{{"remember"}, {"remember", "   "}} {
		if _, err := runOut(t, args...); !errors.Is(err, errRememberEmpty) || strings.Contains(err.Error(), "xyz.memory.v1") {
			t.Fatalf("%v: want a plain empty-text error, got %v", args, err)
		}
	}
	for _, args := range [][]string{{"remember", "--key", k2, "x"}, {"remember", "x", "--dir", d2}, {"remember", "--yes", "x"}} {
		if _, err := runOut(t, args...); !errors.Is(err, errUsage) {
			t.Fatalf("%v: want usage error, got %v", args, err)
		}
	}
	big := strings.Repeat("字", maxText/3+1)
	if _, err := runOut(t, "remember", "--key", k2, "--dir", d2, big); !errors.Is(err, errRememberSize) {
		t.Fatalf("oversized: %v", err)
	}
	if out, err = runOut(t, "remember", "--help"); err != nil || !strings.Contains(out, "remember TEXT") {
		t.Fatalf("remember --help: %v %q", err, out)
	}
}
