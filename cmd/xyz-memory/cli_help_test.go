package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func runOut(t *testing.T, args ...string) (string, error) {
	t.Helper()
	var out bytes.Buffer
	err := run(args, strings.NewReader(""), &out, false, false)
	return out.String(), err
}

// PIT-Z1220-14: help and version requests are answers, not usage errors.
func TestHelpAndVersionExitZero(t *testing.T) {
	full, err := runOut(t, "help")
	if err != nil || !strings.HasPrefix(full, "usage: xyz-memory COMMAND [options]\n") || !strings.Contains(full, "forget ID") {
		t.Fatalf("help: %v %q", err, full)
	}
	if strings.Contains(strings.SplitN(full, "\n", 2)[0], "--key") {
		t.Fatal("first usage line should not demand --key: start and forget do not need it")
	}
	for _, args := range [][]string{{"--help"}, {"-h"}} {
		if got, err := runOut(t, args...); err != nil || got != full {
			t.Fatalf("%v: %v %q", args, err, got)
		}
	}
	want, err := runOut(t, "--version")
	if err != nil || !strings.HasPrefix(want, "xyz-memory ") {
		t.Fatalf("--version: %v %q", err, want)
	}
	if got, err := runOut(t, "version"); err != nil || got != want {
		t.Fatalf("version: %v %q want %q", err, got, want)
	}
	for _, c := range []struct {
		args     []string
		has, not string
	}{
		{[]string{"start", "--help"}, "start [--no-open]", "import --out"},
		{[]string{"forget", "--help"}, "forget ID [--yes", "init-key"},
		{[]string{"forget", "-h"}, "forget ID [--yes", "init-key"},
		{[]string{"forget", "--help"}, "--no-receipt keeps no trace", "init-key"},
		{[]string{"help", "forget"}, "with no warning", "init-key"},
		{[]string{"help", "forget"}, "forget ID [--yes", "init-key"},
		{[]string{"mcp", "--help"}, "mcp [--key FILE", "studio --dir"},
		{[]string{"import", "--help"}, "import --out NEW.xyze", "import-dir"},
		{[]string{"version", "--help"}, "--version, version", "init-key"},
		{[]string{"help", "version"}, "--version, version", "init-key"},
	} {
		got, err := runOut(t, c.args...)
		if err != nil || !strings.HasPrefix(got, "usage: xyz-memory ") || !strings.Contains(got, c.has) || strings.Contains(got, c.not) {
			t.Fatalf("%v: %v %q", c.args, err, got)
		}
	}
	for _, args := range [][]string{{"nosuch", "--help"}, {"help", "nosuch"}, {"help", "forget", "x"}} {
		if _, err := runOut(t, args...); !errors.Is(err, errUsage) {
			t.Fatalf("%v: want usage error, got %v", args, err)
		}
	}
}

// The limits of --no-receipt are written where the person looks before
// choosing it, not only in the confirmation.
func TestReadmeSaysWhatNoReceiptCannotCover(t *testing.T) {
	for file, sentence := range map[string]string{"README.md": "may also be read out, with no warning", "README.zh-CN.md": "也可能读出来，而且没有提示"} {
		raw, err := os.ReadFile(filepath.Join("..", "..", file))
		if err != nil || !strings.Contains(string(raw), sentence) {
			t.Fatalf("%s lacks the --no-receipt limits", file)
		}
	}
}
