package main

import (
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// A vault doubled by an older version: every message is there twice, under two
// IDs. It reads as one, is forgotten as one, and a re-import adds nothing.
func TestDoubledVaultReadsAsOne(t *testing.T) {
	dir, key := filepath.Join(t.TempDir(), "vault"), [32]byte{8}
	at := time.Date(2026, 4, 8, 1, 2, 3, 0, time.UTC)
	msg := func(pos, text string) record {
		return withMeta(makeRecord("chatgpt", zeroSHA, pos, "user", text), at, "出行", "conv-1")
	}
	first, second := msg("cg:0:n1", "国庆想去云南玩一周"), msg("cg:3:n1", "国庆想去云南玩一周")
	for _, rows := range [][]record{{first, msg("cg:0:n2", "带上爸妈")}, {second, msg("cg:3:n2", "带上爸妈")}} {
		// As an older version wrote it: straight into a volume.
		raw, err := encodeRows(rows)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := ingestRecords(dir, key, nil, 100, false); err != nil {
			t.Fatal(err)
		}
		if err := seal(formatConflictFreeVolumeName(dir, raw, at), key, raw); err != nil {
			t.Fatal(err)
		}
	}
	res, err := searchVaultDir(dir, key, "云南", "", 10)
	if err != nil || len(res.Matches) != 1 || res.Total != 2 {
		t.Fatalf("want one of each, got %d matches of %d, %v", len(res.Matches), res.Total, err)
	}
	shown, other := first, second
	if res.Matches[0].ID == second["id"] {
		shown, other = second, first
	}
	// Importing either copy again adds nothing, however often.
	for i := 0; i < 3; i++ {
		if added, skipped, _, err := ingestRecordsToDir(dir, key, []record{first, second}, 100); err != nil || added != 0 || skipped != 2 {
			t.Fatalf("round %d: added %d skipped %d %v", i, added, skipped, err)
		}
	}
	// A change that names the copy not shown counts for the one shown.
	note := keptRecord(datedNote("改去青岛", "2026-12-25", []string{other["id"]}))
	if _, err := ingestRecords(dir, key, []record{note}, 100, true); err != nil {
		t.Fatal(err)
	}
	if snap, err := defaultVaultCache.snapshot(dir, key); err != nil || snap.current(shown["id"]) != note["id"] {
		t.Errorf("the change is lost: %v", err)
	}
	if n, err := forgetRecord(dir, key, other["id"]); n != 1 || err != nil {
		t.Fatal(n, err)
	}
	defaultVaultCache.invalidate(dir, key)
	if out := mcpSearchText(t, dir, key, "云南", 10); strings.Contains(out, "国庆想去云南") {
		t.Fatalf("forgotten, and its copy is still there:\n%s", out)
	}
	if added, _, _, err := ingestRecordsToDir(dir, key, []record{first, second}, 100); err != nil || added != 0 {
		t.Errorf("came back with an import: %d %v", added, err)
	}
}

// The same words at another second or in another chat are another message.
func TestOnlyTheSameMessageIsATwin(t *testing.T) {
	dir, key := filepath.Join(t.TempDir(), "vault"), [32]byte{8}
	at := time.Date(2026, 4, 8, 1, 2, 3, 0, time.UTC)
	rows := []record{
		withMeta(makeRecord("chatgpt", zeroSHA, "1", "user", "好的"), at, "", "a"),
		withMeta(makeRecord("chatgpt", zeroSHA, "2", "user", "好的"), at.Add(time.Second), "", "a"),
		withMeta(makeRecord("chatgpt", zeroSHA, "3", "user", "好的"), at, "", "b"),
		withMeta(makeRecord("chatgpt", zeroSHA, "4", "assistant", "好的"), at, "", "a"),
		makeRecord("text", zeroSHA, "5", "note", "好的"), makeRecord("text", zeroSHA, "6", "note", "好的"),
	}
	if _, _, _, err := ingestRecordsToDir(dir, key, rows, 100); err != nil {
		t.Fatal(err)
	}
	if st, err := vaultStatsDir(dir, key); err != nil || st.Total != len(rows) {
		t.Errorf("%d of %d left, %v", st.Total, len(rows), err)
	}
}
