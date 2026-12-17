//go:build darwin || linux

package kernel

import (
	"errors"
	"fmt"
	"os"
	"testing"
)

// An anonymous pipe accepts the WAL write but rejects fsync. Exercise the real file
// operations so both skipping sync and swallowing its error fail the test.
func TestPutPublicRequiresWALSync(t *testing.T) {
	dir := t.TempDir()
	store, err := OpenUnifiedUltimateStore(dir, 1, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	defer writer.Close()
	path := fmt.Sprintf("/dev/fd/%d", writer.Fd())
	store.sharded.shardFor("public").walPath = path
	if err := store.sharded.PutDurable("control", false); err != nil {
		t.Fatalf("unsynced write: %v", err)
	}
	id, err := store.PutPublic("public", []byte("synthetic"))
	var e *os.PathError
	if id != "" || !errors.As(err, &e) || e.Op != "sync" || e.Path != path {
		t.Fatalf("expected WAL sync failure and no ID, got %q, %v", id, err)
	}
	if _, _, ok := store.GetPublic("public"); ok {
		t.Fatal("failed write visible in cache")
	}
}
