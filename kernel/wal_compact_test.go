package kernel

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestCheckpointBeforeWALReset(t *testing.T) {
	dir := t.TempDir()
	s, err := OpenShardedMmapWAL(dir, 1)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.PutDurable("committed", true); err != nil {
		t.Fatal(err)
	}
	sh := s.shards[0]
	before, err := os.ReadFile(sh.walPath)
	if err != nil || len(before) == 0 {
		t.Fatalf("seed WAL: %v", err)
	}
	fault := errors.New("checkpoint boundary")
	sh.afterCheckpoint = func() error {
		cp := filepath.Join(filepath.Dir(sh.walPath), "checkpoint.midx")
		idx, err := OpenMmapIndex(cp, true)
		if err != nil {
			return err
		}
		defer idx.Close()
		if _, _, ok := idx.LookupZeroCopy("committed"); !ok {
			return errors.New("checkpoint missing key")
		}
		return fault
	}
	if err = s.CompactAllShards(); !errors.Is(err, fault) {
		t.Errorf("checkpoint fault lost: %v", err)
	}
	after, err := os.ReadFile(sh.walPath)
	if err != nil || !bytes.Equal(after, before) {
		t.Fatalf("WAL changed %d -> %d, err=%v", len(before), len(after), err)
	}
	t.Logf("WAL unchanged: %d bytes", len(after))
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := OpenShardedMmapWAL(dir, 1)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	if _, ok := reopened.GetLockFree("committed"); !ok {
		t.Fatal("missing key after replay")
	}
}

func TestCheckpointWriteFailure(t *testing.T) {
	s, err := OpenShardedMmapWAL(t.TempDir(), 1)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err = s.PutDurable("keep", true); err != nil {
		t.Fatal(err)
	}
	path := s.shards[0].walPath
	if err := os.Mkdir(filepath.Join(filepath.Dir(path), "checkpoint.midx"), 0700); err != nil {
		t.Fatal(err)
	}
	if err = s.CompactAllShards(); err == nil {
		t.Fatal("checkpoint rename error lost")
	}
	if raw, err := os.ReadFile(path); err != nil || string(raw) != formatWALLine("P", "keep") {
		t.Fatal("WAL lost")
	}
}

func TestWALResetSyncFailure(t *testing.T) {
	path := filepath.Join(t.TempDir(), "shard.wal")
	before := formatWALLine("P", "committed")
	if err := os.WriteFile(path, []byte(before), 0644); err != nil {
		t.Fatal(err)
	}
	fault := errors.New("sync failed")
	if err := resetWAL(path, func(*os.File) error { return fault }); !errors.Is(err, fault) {
		t.Fatal("lost sync error", err)
	}
	if b, err := os.ReadFile(path); err != nil || string(b) != before {
		t.Fatal("lost original WAL")
	}
	if err := resetWAL(path, (*os.File).Sync); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(path); err != nil || len(b) != 0 {
		t.Fatal("WAL not cleared")
	}
}

func TestRecompactDoesNotDropCheckpointKeys(t *testing.T) {
	dir := t.TempDir()
	open := func() *ShardedMmapWAL {
		t.Helper()
		s, err := OpenShardedMmapWAL(dir, 1)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	read := func(path string) []byte { t.Helper(); b, err := os.ReadFile(path); must(err); return b }
	s := open()
	must(s.PutDurable("a", true))
	must(s.CompactAllShards())
	must(s.Close())

	s = open()
	must(s.PutDurable("b", true))
	wal := s.shards[0].walPath
	cp := filepath.Join(filepath.Dir(wal), "checkpoint.midx")
	old, delta := read(cp), read(wal)
	if err := s.CompactAllShards(); err == nil {
		t.Fatal("incomplete rebuild must stop before replacing checkpoint")
	}
	if !bytes.Equal(read(cp), old) || !bytes.Equal(read(wal), delta) {
		t.Fatal("checkpoint or WAL changed")
	}
	must(s.Close())

	s = open()
	for _, k := range []string{"a", "b"} {
		if _, ok := s.GetLockFree(k); !ok {
			t.Fatalf("lost %s", k)
		}
	}
	// A tombstone explicitly covers a. It must not prevent safe compaction.
	must(s.ForgetDurable("a", true))
	must(s.CompactAllShards())
	if len(read(wal)) != 0 {
		t.Fatal("covered WAL was not cleared")
	}
	must(s.Close())
	s = open()
	defer s.Close()
	if _, ok := s.GetLockFree("a"); ok {
		t.Fatal("forgotten key resurrected")
	}
	if _, ok := s.GetLockFree("b"); !ok {
		t.Fatal("lost b")
	}
}

func TestUnreadableCheckpointKeepsWAL(t *testing.T) {
	dir := t.TempDir()
	s, err := OpenShardedMmapWAL(dir, 1)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.PutDurable("delta", true); err != nil {
		t.Fatal(err)
	}
	path := s.shards[0].walPath
	if err = s.Close(); err != nil {
		t.Fatal(err)
	}
	cp := filepath.Join(filepath.Dir(path), "checkpoint.midx")
	if err = os.WriteFile(cp, []byte("truncated"), 0600); err != nil {
		t.Fatal(err)
	}
	if recovered, err := OpenShardedMmapWAL(dir, 1); err == nil {
		recovered.Close()
		t.Fatal("broken checkpoint treated as empty")
	}
	if raw, err := os.ReadFile(path); err != nil || string(raw) != formatWALLine("P", "delta") {
		t.Fatal("WAL changed")
	}
}
