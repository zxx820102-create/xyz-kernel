package kernel

import (
	"os"
	"strings"
	"testing"
)

// appendRaw appends s to the file at path without any newline handling (simulates a power cut).
func appendRaw(t *testing.T, path, s string) {
	t.Helper()
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString(s); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}

// TestWALCompleteRecordMissingNewlineThenWriteThenRestart is TT-02 red-team finding R1: power
// is cut exactly before the "\n" of a record whose CRC is complete. Recovery used to accept the
// line, count one byte too many and neither truncate nor add the newline, so the next fsynced
// append was glued to it and dropped as a torn tail on the following restart.
// An acknowledged write must survive: key-a (before), key-b (after, fsynced) always; the cut
// record itself is CRC-valid and already applied in memory, so it stays too (memory == disk).
func TestWALCompleteRecordMissingNewlineThenWriteThenRestart(t *testing.T) {
	cases := []struct {
		name    string
		cut     string // the record cut before its "\n"
		present map[string]bool
	}{
		{"put", formatWALLine("P", "key-cut"), map[string]bool{"key-a": true, "key-cut": true, "key-b": true}},
		{"forget-earlier-key", formatWALLine("F", "key-a"), map[string]bool{"key-a": false, "key-b": true}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			s := mustOpenWAL(t, dir, 1)
			if err := s.PutDurable("key-a", true); err != nil {
				t.Fatal(err)
			}
			wal := s.shardFor("key-a").walPath
			if err := s.Close(); err != nil {
				t.Fatal(err)
			}
			appendRaw(t, wal, strings.TrimSuffix(c.cut, "\n"))

			s = mustOpenWAL(t, dir, 1) // recovery must leave a newline-terminated file
			raw, err := os.ReadFile(wal)
			if err != nil {
				t.Fatal(err)
			}
			if len(raw) == 0 || raw[len(raw)-1] != '\n' {
				t.Errorf("after recovery the WAL does not end with a newline: %q", raw)
			}
			if err := s.PutDurable("key-b", true); err != nil {
				t.Fatal(err)
			}
			s = reopenWAL(t, s, dir, 1)
			defer s.Close()
			for k, want := range c.present {
				if _, ok := s.GetLockFree(k); ok != want {
					t.Errorf("%s: key %q present=%v, want %v (acknowledged write lost or tombstone undone)", c.name, k, ok, want)
				}
			}
		})
	}
}

// TestWALMissingNewlineManyRestarts: every restart in a row must keep every acknowledged key.
func TestWALMissingNewlineManyRestarts(t *testing.T) {
	dir := t.TempDir()
	s := mustOpenWAL(t, dir, 1)
	if err := s.PutDurable("k0", true); err != nil {
		t.Fatal(err)
	}
	wal := s.shardFor("k0").walPath
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	keys := []string{"k0"}
	for i := 1; i <= 4; i++ {
		k := "cut" + string(rune('0'+i))
		appendRaw(t, wal, strings.TrimSuffix(formatWALLine("P", k), "\n"))
		keys = append(keys, k)
		s = mustOpenWAL(t, dir, 1)
		ack := "ack" + string(rune('0'+i))
		if err := s.PutDurable(ack, true); err != nil {
			t.Fatal(err)
		}
		keys = append(keys, ack)
		if err := s.Close(); err != nil {
			t.Fatal(err)
		}
	}
	s = mustOpenWAL(t, dir, 1)
	defer s.Close()
	for _, k := range keys {
		if _, ok := s.GetLockFree(k); !ok {
			t.Errorf("key %q lost across restarts", k)
		}
	}
}

// TestPutPublicRejectedKeyLeavesNoBlob kills mutation V10 (pre-check removed): PutDurable would
// still refuse the bad key, but the payload blob would already be stored as an orphan.
func TestPutPublicRejectedKeyLeavesNoBlob(t *testing.T) {
	u, err := OpenUnifiedUltimateStore(t.TempDir(), 4, nil)
	if err != nil {
		t.Fatalf("open unified store: %v", err)
	}
	defer u.Close()
	for _, k := range []string{"wish|x", "wish\nx", "wish\rx", strings.Repeat("k", maxWALKeyBytes+1)} {
		before := u.mesh.Stats()
		if _, err := u.PutPublic(k, []byte("orphan-candidate-payload-"+k[:4])); err == nil {
			t.Fatalf("PutPublic(%q...) accepted a bad key", k[:4])
		}
		after := u.mesh.Stats()
		if after.UniqueBlobCount != before.UniqueBlobCount || after.TotalRawBytes != before.TotalRawBytes {
			t.Errorf("rejected PutPublic(%q...) left a blob behind: before=%+v after=%+v", k[:4], before, after)
		}
	}
}

// TestWALCRLFTailIsATornTail: the writer only ever emits "\n". A record ending in "\r\n" is not
// something we wrote, so it must not be accepted (and must not skew the byte offset used to cut
// the tail); the acknowledged records around it survive. Kills the "\r eaten by the splitter"
// mutation.
func TestWALCRLFTailIsATornTail(t *testing.T) {
	dir := t.TempDir()
	s := mustOpenWAL(t, dir, 1)
	if err := s.PutDurable("key-a", true); err != nil {
		t.Fatal(err)
	}
	wal := s.shardFor("key-a").walPath
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	appendRaw(t, wal, strings.TrimSuffix(formatWALLine("P", "key-crlf"), "\n")+"\r\n")
	s = mustOpenWAL(t, dir, 1)
	if err := s.PutDurable("key-b", true); err != nil {
		t.Fatal(err)
	}
	s = reopenWAL(t, s, dir, 1)
	defer s.Close()
	for k, want := range map[string]bool{"key-a": true, "key-b": true, "key-crlf": false} {
		if _, ok := s.GetLockFree(k); ok != want {
			t.Errorf("key %q present=%v, want %v", k, ok, want)
		}
	}
}
