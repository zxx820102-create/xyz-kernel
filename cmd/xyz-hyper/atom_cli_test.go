package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zxx820102-create/xyz-kernel/kernel/atom"
)

func TestAtomCLISamplesAndCheck(t *testing.T) {
	samples := sampleAtoms()
	if len(samples) != 5 {
		t.Fatalf("want 5 sample atoms, got %d", len(samples))
	}
	p := filepath.Join(t.TempDir(), "atoms.jsonl")
	log := atom.OpenLog(p)
	for _, a := range samples {
		if err := log.Append(a); err != nil {
			t.Fatalf("append %s: %v", a.ID, err)
		}
	}
	if err := runAtomCheck(p); err != nil {
		t.Fatalf("runAtomCheck: %v", err)
	}
}

func writeAtomLines(t *testing.T, path string, lines ...string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
}

func countLines(t *testing.T, path string) int {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return strings.Count(string(b), "\n")
}

// REVIEW-ATOM1-3: batch merge used to write item 1 and then exit 1 on item 2 (rows 1→2).
func TestAtomCLIMergeChecksWholeBatch(t *testing.T) {
	dir := t.TempDir()
	local, remote := filepath.Join(dir, "local.jsonl"), filepath.Join(dir, "remote.jsonl")
	writeAtomLines(t, local, `{"id":"old","from":"a","to":"b","relation":"未知","nature":"假说","author":"alice","consent":{"visibility":"self","pass":"deny","retain":"forever"}}`)
	writeAtomLines(t, remote,
		`{"id":"pub","from":"c","to":"d","relation":"未知","nature":"假说","consent":{"visibility":"public","pass":"allow","retain":"forever"}}`,
		`{"id":"take","from":"a","to":"b2","relation":"未知","nature":"假说","author":"mallory","supersedes":"old","consent":{"visibility":"public","pass":"allow","retain":"forever"}}`,
		`{"id":"nocon","from":"e","to":"f","relation":"未知","nature":"假说"}`,
		`{"id":"gone","from":"g","to":"h","relation":"未知","nature":"假说","consent":{"visibility":"public","pass":"allow","retain":"forget-now"}}`,
		`{"id":"named","from":"i","to":"j","relation":"未知","nature":"假说","consent":{"visibility":"named","pass":"allow","retain":"forever","recipients":["Bob"]}}`)
	rep, err := runAtomMerge(local, remote, "")
	if err != nil {
		t.Fatal(err)
	}
	if rep.Added != 1 || rep.SkippedUnauthorized != 3 || rep.SkippedExpired != 1 || countLines(t, local) != 2 {
		t.Fatalf("merge rep=%+v lines=%d", rep, countLines(t, local))
	}
	rep, err = runAtomMerge(local, remote, "ＢＯＢ")
	if err != nil || rep.Added != 1 || countLines(t, local) != 3 {
		t.Fatalf("named recipient merge rep=%+v err=%v lines=%d", rep, err, countLines(t, local))
	}
	upd := atom.Atom{ID: "old2", From: "a", To: "b3", Relation: "未知", Nature: "假说", Author: "alice", Supersedes: "old",
		Consent: &atom.Consent{Visibility: "self", Pass: "deny", Retain: "forever"}}
	if err := runAtomAppend(local, upd, ""); err == nil {
		t.Fatal("supersede without actor accepted")
	}
	if err := runAtomAppend(local, upd, "ALICE"); err != nil {
		t.Fatalf("supersede by party: %v", err)
	}
	if err := runAtomView(local, "", ""); err != nil {
		t.Fatal(err)
	}
	if err := runAtomView(local, "", "bob"); err != nil {
		t.Fatal(err)
	}
}
