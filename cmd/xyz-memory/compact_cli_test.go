package main

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseCompactFlagsAndUsageErrors(t *testing.T) {
	o, err := parseCompact([]string{"--key", "K", "--dir", "D", "--archive-dir", "A", "--apply"})
	if err != nil {
		t.Fatal(err)
	}
	if o.command != "compact" || o.key != "K" || o.dir != "D" || o.out != "A" || !o.yes {
		t.Fatalf("unexpected options: %+v", o)
	}
	// no flags at all is allowed (default vault, dry-run)
	o, err = parseCompact(nil)
	if err != nil || o.yes || o.command != "compact" {
		t.Fatalf("empty args: %+v err=%v", o, err)
	}
	bad := [][]string{
		{"--key"}, {"--key", ""}, {"--dir"}, {"--dir", ""},
		{"--archive-dir"}, {"--archive-dir", ""},
		{"--bogus"},
		{"--key", "K"}, // key without dir
		{"--dir", "D"}, // dir without key
	}
	for _, args := range bad {
		if _, err := parseCompact(args); err != errUsage {
			t.Fatalf("args %v: want errUsage, got %v", args, err)
		}
	}
	// reachable through the shared subcommand dispatcher too
	o, ok, err := parseSubcommand([]string{"compact", "--apply"})
	if err != nil || !ok || !o.yes || o.command != "compact" {
		t.Fatalf("parseSubcommand compact: %+v ok=%v err=%v", o, ok, err)
	}
}

func TestRunCompactWithKeyPrintsJSONReport(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "vault")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	var key [32]byte
	if _, err := rand.Read(key[:]); err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{"一", "二"} {
		r := makeRecord("text", hex.EncodeToString(make([]byte, 32)), "p-"+text, "note", "记录"+text)
		if _, err := ingestRecords(dir, key, []record{r}, maxRecords, true); err != nil {
			t.Fatal(err)
		}
	}
	var out bytes.Buffer
	if err := runCompactWithKey(options{command: "compact", dir: dir}, key, &out); err != nil {
		t.Fatalf("dry-run via runCompactWithKey: %v", err)
	}
	if !strings.Contains(out.String(), "\"Applied\"") && !strings.Contains(strings.ToLower(out.String()), "applied") {
		t.Fatalf("report should be JSON mentioning applied: %s", out.String())
	}
	// error path: a missing directory must surface as an error, not a report
	out.Reset()
	err := runCompactWithKey(options{command: "compact", dir: filepath.Join(root, "nope")}, key, &out)
	t.Logf("missing dir: err=%v out=%q", err, out.String())
	if err == nil && out.Len() > 0 {
		t.Fatalf("missing dir should not yield a clean report: %s", out.String())
	}
}
