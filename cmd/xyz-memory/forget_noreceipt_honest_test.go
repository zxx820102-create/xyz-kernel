package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// --no-receipt is told as it is, where the person looks before choosing it:
// the confirmation, --help, Studio's confirm box and the README.
func TestNoReceiptSaysWhatItCannotCover(t *testing.T) {
	f := newForgetFixture(t)
	for name, text := range map[string]string{"preview": f.cli(t, "--no-receipt"), "result": f.cli(t, "--yes", "--no-receipt")} {
		if !strings.Contains(text, "更早的旧副本") || !strings.Contains(text, "with no warning") {
			t.Fatalf("%s lacks the --no-receipt limits: %q", name, text)
		}
	}
	var help bytes.Buffer
	if err := run([]string{"forget", "--help"}, nil, &help, false, false); err != nil || !strings.Contains(help.String(), "with no warning") {
		t.Fatalf("--help: %v %q", err, help.String())
	}
	if !strings.Contains(studioHTML, "T().noReceiptNote") {
		t.Fatal("Studio's confirm box does not carry it")
	}
	for file, sentences := range map[string][]string{
		"README.md":       {"with no warning", "older version"},
		"README.zh-CN.md": {"而且没有提示", "旧版"},
	} {
		raw, err := os.ReadFile(filepath.Join("..", "..", file))
		for _, s := range sentences {
			if err != nil || !strings.Contains(string(raw), s) {
				t.Fatalf("%s lacks %q", file, s)
			}
		}
	}
}
