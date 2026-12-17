package kernel

import (
	"bytes"
	"errors"
	"io"
	"os"
	"testing"
)

type simulatedWAL struct {
	*os.File
	fault string
}

var errWALStage = errors.New("simulated storage failure")

func (f simulatedWAL) Write(p []byte) (int, error) {
	switch f.fault {
	case "short":
		return f.File.Write(p[:len(p)/2])
	case "write":
		return 0, errWALStage
	}
	return f.File.Write(p)
}
func (f simulatedWAL) Sync() error {
	if f.fault == "sync" {
		return errWALStage
	}
	return f.File.Sync()
}
func (f simulatedWAL) Close() error {
	err := f.File.Close()
	if f.fault == "close" {
		return errors.Join(err, errWALStage)
	}
	return err
}

func checkWALRejection(t *testing.T, w *walAppender, path string, write func() error) {
	t.Helper()
	before, err := os.ReadFile(path)
	checkStoreErr(t, err)
	for _, fault := range []string{"write", "short", "sync", "close"} {
		w.open = func(path string) (walRecordFile, error) {
			f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0644)
			return simulatedWAL{f, fault}, err
		}
		want := errWALStage
		if fault == "short" {
			want = io.ErrShortWrite
		}
		if err := write(); !errors.Is(err, want) {
			t.Fatalf("stage %s: got %v, want %v", fault, err, want)
		}
		w.open = nil
		after, err := os.ReadFile(path)
		checkStoreErr(t, err)
		if !bytes.Equal(before, after) {
			t.Fatalf("stage %s changed WAL", fault)
		}
	}
}

func TestStoreR2GraphFailures(t *testing.T) {
	dir := t.TempDir()
	s, err := OpenLiveCompressedShardedStore(dir, 1)
	checkStoreErr(t, err)
	put := func(v string) error {
		_, err := s.PutNodeDurable("note", "a", nil, []byte(v), nil)
		return err
	}
	checkStoreErr(t, put("before"))
	sh := s.shards[0]
	checkWALRejection(t, &sh.appendLog, sh.walPath, func() error { return put("failed") })
	if s.mesh.Stats().NodeCount != 1 {
		t.Fatal("node published after failure")
	}
	checkStoreErr(t, put("after"))
	s, err = OpenLiveCompressedShardedStore(dir, 1)
	checkStoreErr(t, err)
	if s.mesh.Stats().NodeCount != 2 {
		t.Fatal("restart disagrees with acknowledged writes")
	}
}

func TestStoreR2KeyFailures(t *testing.T) {
	dir := t.TempDir()
	s := mustOpenWAL(t, dir, 1)
	checkStoreErr(t, s.PutDurable("before", true))
	sh := s.shards[0]
	checkWALRejection(t, &sh.appendLog, sh.walPath, func() error { return s.PutDurable("failed", true) })
	checkWALRejection(t, &sh.appendLog, sh.walPath, func() error { return s.ForgetDurable("before", true) })
	checkStoreErr(t, s.PutDurable("after", true))
	s = reopenWAL(t, s, dir, 1)
	defer s.Close()
	for k, want := range map[string]bool{"before": true, "failed": false, "after": true} {
		if _, ok := s.GetLockFree(k); ok != want {
			t.Errorf("%s: got %t, want %t", k, ok, want)
		}
	}
}

func TestStoreR2BoundedMiss(t *testing.T) {
	n := NewNanoIndex(0)
	for i := range n.slots {
		n.slots[i] = nanoSlot{hash: 1, count: 1}
	}
	for i := range n.bloom.bits {
		n.bloom.bits[i] = ^uint64(0)
	}
	if _, _, ok := n.LookupZeroAlloc("missing"); ok {
		t.Fatal("unexpected hit")
	}
	n.Insert("new", 7)
	if id, _, ok := n.LookupZeroAlloc("new"); !ok || id != 7 {
		t.Fatal("lost insert after forced saturation")
	}
}

func TestStoreR2ReadOwned(t *testing.T) {
	u, err := OpenUnifiedUltimateStore(t.TempDir(), 1, nil)
	checkStoreErr(t, err)
	defer u.Close()
	_, err = u.PutPublic("Note", []byte("original"))
	checkStoreErr(t, err)
	data, _, ok := u.GetPublic("note")
	if !ok {
		t.Fatal("not found")
	}
	data[0] = 'X'
	if data, _, _ := u.GetPublic("Note"); string(data) != "original" {
		t.Fatal("caller mutated saved value")
	}
}
