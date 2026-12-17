//go:build darwin || linux

package kernel

import (
	"errors"
	"io"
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

	// Inject the actual pipe writer, not a re-open through a platform-specific
	// descriptor path. Each append owns its writer and must close it.
	sh := store.sharded.shardFor("public")
	pipe := func() (*os.File, string) {
		reader, writer, err := os.Pipe()
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = reader.Close(); _ = writer.Close() })
		sh.appendLog.open = func(string) (walRecordFile, error) { return writer, nil }
		return reader, writer.Name()
	}
	verify := func(reader *os.File, key string) {
		t.Helper()
		expected := formatWALLine("P", key)
		b := make([]byte, len(expected))
		if _, err := io.ReadFull(reader, b); err != nil || string(b) != expected {
			t.Fatalf("pipe write %q: %q %v", key, b, err)
		}
	}
	control, _ := pipe()
	if err := store.sharded.PutDurable("control", false); err != nil {
		t.Fatalf("unsynced write: %v", err)
	}
	verify(control, "control")
	reader, path := pipe()
	id, err := store.PutPublic("public", []byte("synthetic"))
	var e *os.PathError
	if id != "" || !errors.As(err, &e) || e.Op != "sync" || e.Path != path {
		t.Fatalf("expected WAL sync failure and no ID, got %q, %v", id, err)
	}
	verify(reader, "public")
	if _, _, ok := store.GetPublic("public"); ok {
		t.Fatal("failed write visible in cache")
	}
}
