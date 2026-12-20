package atom

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type noopForget struct{ ids []string }

func (n *noopForget) OnForget(id string) error { n.ids = append(n.ids, id); return nil }

func TestLogAppendSupersedesAndConsentParty(t *testing.T) {
	path := filepath.Join(t.TempDir(), "atoms.jsonl")
	log := OpenLog(path)
	v1 := Atom{
		ID: "m1", From: "alice", To: "note", Relation: "未知", Nature: "假说", Author: "alice",
		Consent: &Consent{Visibility: "self", Pass: "deny", Retain: "forever", Subject: "bob"},
	}
	if err := log.Append(v1); err != nil {
		t.Fatalf("append v1: %v", err)
	}
	// Duplicate ID rejected
	if err := log.Append(v1); err == nil || !strings.Contains(err.Error(), "duplicate") {
		t.Fatalf("expected duplicate id rejection, got %v", err)
	}
	// Unknown Supersedes rejected
	unknown := v1
	unknown.ID, unknown.Supersedes = "m_unk", "missing-id"
	if err := log.AppendAs(unknown, "alice"); err == nil || !strings.Contains(err.Error(), "unknown") {
		t.Fatalf("expected unknown supersedes rejection, got %v", err)
	}
	// Self-supersede rejected
	self := v1
	self.ID, self.Supersedes = "m_self", "m_self"
	if err := log.AppendAs(self, "alice"); err == nil || !strings.Contains(err.Error(), "self-supersede") {
		t.Fatalf("expected self-supersede rejection, got %v", err)
	}
	// Spoofed Author on plain Append (no authenticated actor) rejected
	spoof := v1
	spoof.ID, spoof.Supersedes, spoof.Author = "m2", "m1", "alice"
	spoof.Consent = &Consent{Visibility: "public", Pass: "allow", Retain: "forever", Subject: "bob"}
	if err := log.Append(spoof); err == nil || !strings.Contains(err.Error(), "only party") {
		t.Fatalf("expected spoofed Append rejection, got %v", err)
	}
	stranger := v1
	stranger.ID, stranger.Supersedes, stranger.Author = "m2", "m1", "mallory"
	stranger.Consent = &Consent{Visibility: "public", Pass: "allow", Retain: "forever", Subject: "bob"}
	if err := log.AppendAs(stranger, "mallory"); err == nil || !strings.Contains(err.Error(), "only party") {
		t.Fatalf("expected non-party consent rejection, got %v", err)
	}
	v2 := v1
	v2.ID, v2.Supersedes, v2.Author = "m2", "m1", "bob"
	v2.Consent = &Consent{Visibility: "named", Pass: "deny", Retain: "forget-now", Subject: "bob"}
	if err := log.AppendAs(v2, "bob"); err != nil {
		t.Fatalf("subject consent update rejected: %v", err)
	}
	// Fork (second supersede of m1) rejected
	fork := v1
	fork.ID, fork.Supersedes = "m3", "m1"
	if err := log.AppendAs(fork, "alice"); err == nil || !strings.Contains(err.Error(), "already superseded") {
		t.Fatalf("expected single active version fork rejection, got %v", err)
	}
	if cur, err := log.Current(); err != nil || len(cur) != 1 || cur[0].ID != "m2" {
		t.Fatalf("unexpected current: %+v err=%v", cur, err)
	}
	// Oversize (>64KB) line and truncated trailing line are skipped and counted instead of failing ReadAll
	bigLine := `{"id":"big","from":"a","to":"` + strings.Repeat("x", maxLogLineBytes+100) + `","relation":"未知","nature":"假说"}` + "\n"
	truncLine := `{"id":"trunc","from":"a"`
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatalf("open for corrupt append: %v", err)
	}
	_, _ = f.WriteString(bigLine + truncLine)
	_ = f.Close()
	all, stats, err := log.ReadAllWithStats()
	if err != nil {
		t.Fatalf("ReadAllWithStats failed on oversize/truncated lines: %v", err)
	}
	if len(all) != 2 || stats.SkippedOversize != 1 || stats.SkippedTruncated != 1 {
		t.Fatalf("unexpected read stats len=%d stats=%+v", len(all), stats)
	}
	var hook ForgetHook = &noopForget{}
	if err := hook.OnForget("m2"); err != nil {
		t.Fatalf("forget hook: %v", err)
	}
}

func TestLogTailAndOversize(t *testing.T) {
	p := filepath.Join(t.TempDir(), "a.jsonl")
	l := OpenLog(p)
	if err := l.Append(ceFact()); err != nil {
		t.Fatal(err)
	}
	f, err := os.OpenFile(p, os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = f.WriteString("{\"id\":\"partial"); err != nil {
		t.Fatal(err)
	}
	f.Close()
	next := ceFact()
	next.ID = "new"
	if err := l.Append(next); err != nil {
		t.Fatalf("append after cut tail: %v", err)
	}
	all, _, err := l.ReadAllWithStats()
	if err != nil || len(all) != 2 || all[1].ID != "new" {
		t.Fatalf("record after cut tail lost: n=%d err=%v", len(all), err)
	}
	big := ceFact()
	big.ID = "large"
	big.To = strings.Repeat("x", 70000)
	if err := l.Append(big); err == nil {
		if all, _, _ := l.ReadAllWithStats(); len(all) != 3 {
			t.Fatalf("70KB append reported success but is unreadable (n=%d)", len(all))
		}
	}
}

func TestLogBatchAllOrNothing(t *testing.T) {
	p := filepath.Join(t.TempDir(), "b.jsonl")
	l := OpenLog(p)
	if err := l.Append(ceFact()); err != nil {
		t.Fatal(err)
	}
	ok1, ok2, dup := ceFact(), ceFact(), ceFact()
	ok1.ID, ok2.ID = "b1", "b2"
	for _, batch := range [][]Atom{{ok1, dup}, {ok1, ok1}, {ok1, {ID: "bad", Relation: "随便"}}, {ok1, {ID: " pad "}}} {
		if err := l.AppendBatchAs(batch, ""); err == nil {
			t.Fatalf("bad batch %v accepted", batch)
		}
		if all, _ := l.ReadAll(); len(all) != 1 {
			t.Fatalf("failed batch wrote %d records", len(all)-1)
		}
	}
	chained := ok2
	chained.Supersedes = ok1.ID
	if err := l.AppendBatchAs([]Atom{ok1, chained}, "alice"); err != nil {
		t.Fatalf("batch whose 2nd item supersedes the 1st: %v", err)
	}
	if cur, _ := l.Current(); len(cur) != 2 {
		t.Fatalf("current after batch: %d", len(cur))
	}
}
