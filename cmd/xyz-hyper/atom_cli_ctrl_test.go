package main

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode"
)

const atomPubTail = `"relation":"未知","nature":"假说","consent":{"visibility":"public","pass":"allow","retain":"forever"}}`

// REVIEW-ATOM1-1 (claude-drain rev1): a 15KB remote line of "<" was re-encoded to 90KB and failed the whole
// CLI merge; a line that really re-encodes over the limit (U+2028 is always escaped) must be skipped alone.
func TestAtomCLIMergeOversizeLineSkippedAlone(t *testing.T) {
	dir := t.TempDir()
	local, remote := filepath.Join(dir, "local.jsonl"), filepath.Join(dir, "remote.jsonl")
	writeAtomLines(t, remote,
		`{"id":"lt","from":"a","to":"`+strings.Repeat("<", 15000)+`",`+atomPubTail,
		`{"id":"wide","from":"a","to":"`+strings.Repeat("\u2028", 15000)+`",`+atomPubTail,
		`{"id":"good","from":"c","to":"d",`+atomPubTail)
	rep, err := runAtomMerge(local, remote, "")
	if err != nil || rep.Added != 2 || rep.SkippedInvalid != 1 || countLines(t, local) != 2 {
		t.Fatalf("merge rep=%+v err=%v", rep, err)
	}
}

func captureStdout(t *testing.T, fn func() error) string {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	old := os.Stdout
	os.Stdout = w
	done := make(chan []byte)
	go func() { b, _ := io.ReadAll(r); done <- b }()
	runErr := fn()
	os.Stdout = old
	w.Close()
	out := <-done
	if runErr != nil {
		t.Fatal(runErr)
	}
	return string(out)
}

// REVIEW-ATOM1-1 (claude-drain rev1): remote-merged ESC[2J, OSC titles and RLO reached the terminal via atom view.
func TestAtomCLIViewPrintsNoControls(t *testing.T) {
	dir := t.TempDir()
	local, remote := filepath.Join(dir, "local.jsonl"), filepath.Join(dir, "remote.jsonl")
	writeAtomLines(t, remote,
		`{"id":"esc","from":"x\u001b]0;pwned\u0007\u001b[2J","to":"t1",`+atomPubTail,
		`{"id":"esc2","from":"x\u001b]0;pwned\u0007\u001b[2J","to":"t2\u202e\u2028\u0085",`+atomPubTail)
	if rep, err := runAtomMerge(local, remote, ""); err != nil || rep.Added != 2 {
		t.Fatalf("merge rep=%+v err=%v", rep, err)
	}
	out := captureStdout(t, func() error { return runAtomView(local, "", "") }) +
		captureStdout(t, func() error { return runAtomCheck(local) })
	for _, r := range out {
		if r != '\n' && (unicode.In(r, unicode.Cc, unicode.Cf, unicode.Zl, unicode.Zp)) {
			t.Fatalf("view/check printed control rune %U: %q", r, out)
		}
	}
	if !strings.Contains(out, "FORK x]0;pwned[2J (未知): 2/2 branches shown") {
		t.Errorf("fork line missing or unexpected: %q", out)
	}
}
