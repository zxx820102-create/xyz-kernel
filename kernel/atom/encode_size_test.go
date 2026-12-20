package atom

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func rev2Pub(id, to string) Atom {
	return Atom{ID: id, From: "a", To: to, Relation: "未知", Nature: "假说", Author: "alice",
		Consent: &Consent{Visibility: "public", Pass: "allow", Retain: "forever"}}
}

// REVIEW-ATOM1-1 (claude-drain rev1): json.Marshal turned 12KB of "<" into 73,879 bytes and rejected it.
func TestEncodeRecordKeepsHTMLRunes(t *testing.T) {
	p := filepath.Join(t.TempDir(), "a.jsonl")
	if err := OpenLog(p).Append(rev2Pub("lt", strings.Repeat("<>&", 4*1024))); err != nil {
		t.Fatalf("12KB of <>& rejected: %v", err)
	}
	raw, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "\\\u003c") || len(raw) > 13*1024 {
		t.Errorf("record escaped HTML runes: %d bytes", len(raw))
	}
}

// A remote line under the read limit can re-encode over it (U+2028 is always escaped, 3→6 bytes);
// the merge preflight must count it as invalid so the rest of the batch still lands.
func TestMergePreflightChecksEncodedSize(t *testing.T) {
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	wide := rev2Pub("wide", strings.Repeat("\u2028", 15000))
	out, rep := MergeAtomsFor(nil, []Atom{wide, rev2Pub("good", "b")}, MergeOptions{Now: now})
	if rep.SkippedInvalid != 1 || rep.Added != 1 {
		t.Fatalf("preflight rep=%+v", rep)
	}
	if err := OpenLog(filepath.Join(t.TempDir(), "l.jsonl")).AppendBatchAs(out, ""); err != nil {
		t.Fatalf("batch after preflight failed: %v", err)
	}
}
