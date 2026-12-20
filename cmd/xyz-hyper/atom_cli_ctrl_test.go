package main

import (
	"path/filepath"
	"strings"
	"testing"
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
