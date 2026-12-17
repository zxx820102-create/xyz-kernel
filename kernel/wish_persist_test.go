package kernel

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestWishReadOnly(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("mode bits do not block creation here")
	}
	dir := filepath.Join(t.TempDir(), "sea")
	d, err := OpenDistributedWishSea(dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chmod(dir, 0700); err != nil {
			t.Error(err)
		}
	})
	_, err = d.PostWishDurable("author", "tag", "synthetic", true)
	if !errors.Is(err, ErrCarePersist) || !errors.Is(err, os.ErrPermission) {
		t.Errorf("expected persistence and permission errors, got %v", err)
	}
	if len(d.commons.wishes) != 0 || len(d.pubTrie.items) != 0 {
		t.Error("uncommitted wish in memory")
	}
	if err := d.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := OpenDistributedWishSea(dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	if len(reopened.commons.wishes) != 0 || len(reopened.pubTrie.items) != 0 {
		t.Fatal("uncommitted wish replayed")
	}
}

func TestWishPersistAndRetry(t *testing.T) {
	dir := t.TempDir()
	d, err := OpenDistributedWishSea(dir, &[32]byte{})
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	w, err := d.PostWishDurable("author", "tag", "synthetic", true)
	if err != nil {
		t.Fatal(err)
	}
	root := d.PublicRootHex()
	path := d.pubLog
	d.pubLog = dir
	if _, err = d.ConfirmFulfilledDurable(w.ID, "author", "helper"); !errors.Is(err, ErrCarePersist) {
		t.Fatalf("confirm: %v", err)
	}
	if d.commons.wishes[w.ID].Fulfilled || d.commons.fulfilledCnt != 0 || d.PublicRootHex() != root {
		t.Fatal("failed confirmation published")
	}
	d.pubLog = path
	if _, err = d.ConfirmFulfilledDurable(w.ID, "author", "retry"); err != nil {
		t.Fatal(err)
	}
	if d.commons.wishes[w.ID].HelperID != "retry" || d.commons.fulfilledCnt != 1 {
		t.Fatal("retry lost")
	}
	d.store.privPath = dir
	if _, err = d.PostWishDurable("author", "tag", "synthetic private", false); !errors.Is(err, ErrCarePersist) {
		t.Fatalf("private: %v", err)
	}
	if len(d.commons.wishes) != 1 || len(d.store.privBlobs) != 0 {
		t.Fatal("failed private wish published")
	}
}

type faultRecord struct {
	stage string
	calls string
}

var errRecordFault = errors.New("injected record fault")

func (f *faultRecord) Write(p []byte) (int, error) {
	f.calls += "W"
	if f.stage == "write" {
		return 0, errRecordFault
	}
	if f.stage == "short" {
		return len(p) - 1, nil
	}
	return len(p), nil
}
func (f *faultRecord) Sync() error {
	f.calls += "S"
	if f.stage == "sync" {
		return errRecordFault
	}
	return nil
}
func (f *faultRecord) Close() error {
	f.calls += "C"
	if f.stage == "close" {
		return errRecordFault
	}
	return nil
}

func TestWishRecordErrors(t *testing.T) {
	for _, tc := range []struct {
		stage, calls string
		want         error
	}{
		{"ok", "WSC", nil}, {"write", "WC", errRecordFault}, {"short", "WC", io.ErrShortWrite},
		{"sync", "WSC", errRecordFault}, {"close", "WSC", errRecordFault},
	} {
		t.Run(tc.stage, func(t *testing.T) {
			f := &faultRecord{stage: tc.stage}
			if err := writeRecord(f, []byte("record")); !errors.Is(err, tc.want) || f.calls != tc.calls {
				t.Fatalf("calls=%s err=%v", f.calls, err)
			}
		})
	}
}

func TestWishIndexFailureKeepsPriorLog(t *testing.T) {
	dir := t.TempDir()
	d, err := OpenDistributedWishSea(dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	w, err := d.PostWishDurable("author", "tag", "first", true)
	if err != nil {
		t.Fatal(err)
	}
	root := d.PublicRootHex()
	for _, sh := range d.store.sharded.shards {
		sh.walPath = dir
	}
	if _, err = d.PostWishDurable("author", "tag", "second", true); !errors.Is(err, ErrCarePersist) {
		t.Fatalf("index failure: %v", err)
	}
	if err := d.Close(); err != nil {
		t.Fatal(err)
	}
	d, err = OpenDistributedWishSea(dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	if len(d.commons.wishes) != 1 || d.commons.wishes[w.ID] == nil || d.PublicRootHex() != root {
		t.Fatal("replay after index failure did not preserve just the first wish")
	}
}
