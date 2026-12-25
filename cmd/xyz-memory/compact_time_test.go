package main

import (
	"path/filepath"
	"testing"
	"time"

	core "github.com/zxx820102-create/xyz-kernel/kernel"
)

// A hand-written note has no time of its own: the only trace of when it was
// saved is the name of its volume. Compacting must not turn that into today.
func TestCompactKeepsWhenNotesWereSaved(t *testing.T) {
	dir, key := filepath.Join(t.TempDir(), "vault"), [32]byte{3}
	if err := core.MkdirPrivate(dir); err != nil {
		t.Fatal(err)
	}
	note1 := makeRecord("text", zeroSHA, "n1", "note", "周会定在周一上午")
	note2 := makeRecord("text", zeroSHA, "n2", "note", "周会定在周四下午")
	bare := makeRecord("chatgpt", zeroSHA, "m1", "user", "旧版导入时没带时间的一句")
	for i, rows := range [][]record{{note1, bare}, {note2}} {
		raw, err := encodeRows(rows)
		if err != nil {
			t.Fatal(err)
		}
		when := time.Date(2026, time.Month(2+2*i), 3, 4, 5, 6, 0, time.UTC)
		if err := seal(formatConflictFreeVolumeName(dir, raw, when), key, raw); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := compactVaultDir(dir, key, filepath.Join(t.TempDir(), "archive"), true, maxRecords); err != nil {
		t.Fatal(err)
	}
	defaultVaultCache.invalidate(dir, key)
	snap, err := defaultVaultCache.snapshot(dir, key)
	if err != nil {
		t.Fatal(err)
	}
	for id, want := range map[string]string{note1["id"]: "2026-02-03T04:05:06Z", note2["id"]: "2026-04-03T04:05:06Z"} {
		if got, ok := snap.timeOf(id); !ok || got.Format(timeLayout) != want {
			t.Errorf("after compact %q is dated %v, want %s", snap.byID[id]["text"], got, want)
		}
	}
	// An export message keeps no invented time, so importing the same export
	// again can still supply the real one instead of ending in a conflict.
	if got := snap.byID[bare["id"]]["time"]; got != "" {
		t.Fatalf("export message got an invented time %q", got)
	}
	real := withMeta(makeRecord("chatgpt", zeroSHA, "m1", "user", "旧版导入时没带时间的一句"), time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC), "", "")
	if _, _, _, err := ingestRecordsToDir(dir, key, []record{real, makeRecord("text", zeroSHA, "n1", "note", "周会定在周一上午")}, 100); err != nil {
		t.Fatalf("re-import after compact: %v", err)
	}
}

// The same sentence typed on two computers, each compacted there, carries two
// saved times. They must merge to the earlier one, whichever volume is read
// first: a conflict here would stop the whole vault from opening.
func TestTwoSavedTimesOfOneNoteAreNotAConflict(t *testing.T) {
	early, late := makeRecord("text", zeroSHA, "n", "note", "一句"), makeRecord("text", zeroSHA, "n", "note", "一句")
	early["time"], late["time"] = "2026-02-03T04:05:06Z", "2026-04-03T04:05:06Z"
	for _, pair := range [][2]record{{early, late}, {late, early}} {
		if got, ok := mergeRecords(pair[0], pair[1]); !ok || got["time"] != early["time"] {
			t.Fatalf("got %v ok=%v, want the earlier time", got["time"], ok)
		}
	}
	early["role"], late["role"] = "user", "user"
	if _, ok := mergeRecords(early, late); ok {
		t.Fatal("two different times on an export message must still conflict")
	}
}
