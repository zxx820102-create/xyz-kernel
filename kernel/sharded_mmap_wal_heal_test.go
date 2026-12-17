package kernel

import (
	"errors"
	"os"
	"strings"
	"testing"
)

// faultyHealFile wraps the real file but fails the chosen step with errInjected, so the heal
// path's Truncate / WriteAt / Sync / Close errors can each be reached (a chmod trick only ever
// fails the open). Kills mutations V7 (Truncate/Sync error swallowed) and V11 (Close error
// swallowed).
type faultyHealFile struct {
	f                                   *os.File
	failTruncate, failWriteAt, failSync bool
	failClose                           bool
}

var errInjected = errors.New("injected heal failure")

func (h *faultyHealFile) Truncate(n int64) error {
	if h.failTruncate {
		return errInjected
	}
	return h.f.Truncate(n)
}
func (h *faultyHealFile) WriteAt(p []byte, off int64) (int, error) {
	if h.failWriteAt {
		return 0, errInjected
	}
	return h.f.WriteAt(p, off)
}
func (h *faultyHealFile) Sync() error {
	if h.failSync {
		return errInjected
	}
	return h.f.Sync()
}
func (h *faultyHealFile) Close() error {
	cErr := h.f.Close() // really release the descriptor
	if h.failClose {
		return errInjected
	}
	return cErr
}

// walWithTail builds a 1-shard WAL holding key-a followed by tail (no trailing newline) and
// returns the dir.
func walWithTail(t *testing.T, tail string) string {
	t.Helper()
	dir := t.TempDir()
	s := mustOpenWAL(t, dir, 1)
	if err := s.PutDurable("key-a", true); err != nil {
		t.Fatal(err)
	}
	wal := s.shardFor("key-a").walPath
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	appendRaw(t, wal, tail)
	return dir
}

func TestWALHealFailuresSurface(t *testing.T) {
	torn := "P|half_written|deadbeef_bad"                            // bad CRC tail -> Truncate path
	cutNL := strings.TrimSuffix(formatWALLine("P", "key-cut"), "\n") // good CRC, no "\n" -> WriteAt path
	cases := []struct {
		name  string
		tail  string
		fault faultyHealFile
	}{
		{"truncate-fails", torn, faultyHealFile{failTruncate: true}},
		{"sync-after-truncate-fails", torn, faultyHealFile{failSync: true}},
		{"close-after-truncate-fails", torn, faultyHealFile{failClose: true}},
		{"newline-write-fails", cutNL, faultyHealFile{failWriteAt: true}},
		{"sync-after-newline-fails", cutNL, faultyHealFile{failSync: true}},
		{"close-after-newline-fails", cutNL, faultyHealFile{failClose: true}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dir := walWithTail(t, c.tail)
			old := openWALForHeal
			t.Cleanup(func() { openWALForHeal = old })
			calls := 0
			openWALForHeal = func(path string) (walHealFile, error) {
				f, err := os.OpenFile(path, os.O_WRONLY, 0o644)
				if err != nil {
					return nil, err
				}
				calls++
				h := c.fault
				h.f = f
				return &h, nil
			}
			s, err := OpenShardedMmapWAL(dir, 1)
			if err == nil {
				s.Close()
				t.Fatalf("recovery reported success although the heal step failed (a later write could be glued to the tail)")
			}
			if !errors.Is(err, errInjected) {
				t.Fatalf("err = %v, want the injected heal failure wrapped", err)
			}
			if calls != 1 {
				t.Fatalf("heal opened %d times, want 1", calls)
			}
		})
	}
}

// TestWALHealGoesThroughSeamOnce: with a pass-through file the heal still works and is used
// exactly once per damaged shard (and never for a clean WAL).
func TestWALHealGoesThroughSeamOnce(t *testing.T) {
	old := openWALForHeal
	t.Cleanup(func() { openWALForHeal = old })
	calls := 0
	openWALForHeal = func(path string) (walHealFile, error) {
		calls++
		return os.OpenFile(path, os.O_WRONLY, 0o644)
	}
	dir := t.TempDir()
	s := mustOpenWAL(t, dir, 1)
	if err := s.PutDurable("key-a", true); err != nil {
		t.Fatal(err)
	}
	wal := s.shardFor("key-a").walPath
	s = reopenWAL(t, s, dir, 1)
	if calls != 0 {
		t.Fatalf("clean WAL healed %d times", calls)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	appendRaw(t, wal, "P|torn|zz")
	s = mustOpenWAL(t, dir, 1)
	defer s.Close()
	if calls != 1 {
		t.Fatalf("damaged WAL healed %d times, want 1", calls)
	}
}
