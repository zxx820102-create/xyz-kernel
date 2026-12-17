package kernel

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"
)

// reopenWAL closes s and opens the same directory again (a restart).
func reopenWAL(t *testing.T, s *ShardedMmapWAL, dir string, n int) *ShardedMmapWAL {
	t.Helper()
	if err := s.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
	s2, err := OpenShardedMmapWAL(dir, n)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	return s2
}

// TestWALOddKeysDoNotEatNeighbours is the table-driven form of the three data-loss probes
// (pipe, newline, 70000 bytes) plus CR and the 32KB boundary. A key that cannot be framed must
// be refused with ErrBadWALKey and must never cost an earlier or later acknowledged write.
func TestWALOddKeysDoNotEatNeighbours(t *testing.T) {
	cases := []struct {
		name    string
		bad     string
		wantErr bool
		probe   bool // one of the three original probes
	}{
		{"probe-pipe", "a|b", true, true},
		{"probe-newline", "x\ny", true, true},
		{"probe-70000B", strings.Repeat("k", 70000), true, true},
		{"cr", "x\ry", true, false},
		{"just-over-32KB", strings.Repeat("k", 32<<10+1), true, false},
		{"exactly-32KB-ok", strings.Repeat("k", 32<<10), false, false},
		{"chinese-ok", "愿-光与爱-温暖", false, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			s, err := OpenShardedMmapWAL(dir, 1)
			if err != nil {
				t.Fatal(err)
			}
			if err := s.PutDurable("before", true); err != nil {
				t.Fatalf("put before: %v", err)
			}
			perr := s.PutDurable(tc.bad, true)
			if tc.wantErr && !errors.Is(perr, ErrBadWALKey) {
				t.Errorf("PutDurable(bad) err=%v, want ErrBadWALKey", perr)
			}
			if !tc.wantErr && perr != nil {
				t.Errorf("PutDurable(good) err=%v, want nil", perr)
			}
			ferr := s.ForgetDurable(tc.bad+"-never-existed", true)
			if tc.wantErr && !errors.Is(ferr, ErrBadWALKey) {
				t.Errorf("ForgetDurable(bad) err=%v, want ErrBadWALKey", ferr)
			}
			if err := s.PutDurable("after", true); err != nil {
				t.Fatalf("put after: %v", err)
			}
			s = reopenWAL(t, s, dir, 1)
			defer s.Close()
			_, okB := s.GetLockFree("before")
			_, okA := s.GetLockFree("after")
			_, okBad := s.GetLockFree(strings.ToLower(tc.bad))
			if tc.probe {
				t.Logf("WALPROBE case=%s after_survived=%v", tc.name, okA)
			}
			if !okB || !okA {
				t.Errorf("DATA LOSS after restart: before=%v after=%v", okB, okA)
			}
			if tc.wantErr && okBad {
				t.Errorf("rejected key is present after restart")
			}
			if !tc.wantErr && !okBad {
				t.Errorf("accepted key lost after restart")
			}
		})
	}
}

// TestPutPublicPassesBadKeyError checks the error travels up through UnifiedUltimateStore.
func TestPutPublicPassesBadKeyError(t *testing.T) {
	u, err := OpenUnifiedUltimateStore(t.TempDir(), 4, nil)
	if err != nil {
		t.Skipf("unified store unavailable: %v", err)
	}
	defer u.Close()
	if _, err := u.PutPublic("wish|x", []byte("hello")); !errors.Is(err, ErrBadWALKey) {
		t.Fatalf("PutPublic err=%v, want ErrBadWALKey", err)
	}
	if _, err := u.PutPublic("wish/ok", []byte("hello")); err != nil {
		t.Fatalf("PutPublic good key: %v", err)
	}
}

// TestWALTornTailThenWriteThenRestart: a torn tail (no trailing newline) must be cut off, not
// merely skipped, otherwise the next acknowledged write is glued to the garbage and dies on
// the following restart. Kills mutation M8 (Truncate dropped).
func TestWALTornTailThenWriteThenRestart(t *testing.T) {
	dir := t.TempDir()
	s, err := OpenShardedMmapWAL(dir, 1)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.PutDurable("key-A", true); err != nil {
		t.Fatal(err)
	}
	wal := s.shardFor("key-A").walPath
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	f, err := os.OpenFile(wal, os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString("P|half_written_by_power_cut|deadbeef_bad"); err != nil { // no "\n"
		t.Fatal(err)
	}
	f.Close()

	s = mustOpenWAL(t, dir, 1) // heals the tail
	if err := s.PutDurable("key-B", true); err != nil {
		t.Fatal(err)
	}
	s = reopenWAL(t, s, dir, 1)
	defer s.Close()
	for _, k := range []string{"key-a", "key-b"} {
		if _, ok := s.GetLockFree(k); !ok {
			t.Errorf("key %q lost after torn-tail heal + write + restart", k)
		}
	}
	if _, ok := s.GetLockFree("half_written_by_power_cut"); ok {
		t.Errorf("torn garbage accepted")
	}
}

func mustOpenWAL(t *testing.T, dir string, n int) *ShardedMmapWAL {
	t.Helper()
	s, err := OpenShardedMmapWAL(dir, n)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	return s
}

// TestWALLegacyLongLineStillReadable: an old WAL that already holds a 70000-byte key line
// (written before the key limit) must replay completely, including the lines after it.
func TestWALLegacyLongLineStillReadable(t *testing.T) {
	dir := t.TempDir()
	sDir := filepath.Join(dir, "shard_00")
	if err := os.MkdirAll(sDir, 0o755); err != nil {
		t.Fatal(err)
	}
	long := strings.Repeat("k", 70000)
	wal := formatWALLine("P", "legacy-before") + formatWALLine("P", long) + formatWALLine("P", "legacy-after")
	if err := os.WriteFile(filepath.Join(sDir, "shard.wal"), []byte(wal), 0o644); err != nil {
		t.Fatal(err)
	}
	s := mustOpenWAL(t, dir, 1)
	defer s.Close()
	for _, k := range []string{"legacy-before", long, "legacy-after"} {
		if _, ok := s.GetLockFree(k); !ok {
			t.Errorf("legacy key (len %d) lost on replay", len(k))
		}
	}
}

// TestWALScannerErrorIsNotATornTail: a line the scanner cannot read at all (>1MB) is an I/O
// level failure; recovery must say so and leave the file untouched, not silently drop the rest.
func TestWALScannerErrorIsNotATornTail(t *testing.T) {
	dir := t.TempDir()
	sDir := filepath.Join(dir, "shard_00")
	if err := os.MkdirAll(sDir, 0o755); err != nil {
		t.Fatal(err)
	}
	huge := "P|" + strings.Repeat("z", 2<<20) + "\n"
	wal := []byte(formatWALLine("P", "ok-1") + huge + formatWALLine("P", "ok-2"))
	p := filepath.Join(sDir, "shard.wal")
	if err := os.WriteFile(p, wal, 0o644); err != nil {
		t.Fatal(err)
	}
	s, err := OpenShardedMmapWAL(dir, 1)
	if err == nil {
		s.Close()
		t.Fatalf("open succeeded although the WAL has an unreadable line; data after it is silently ignored")
	}
	if fi, e := os.Stat(p); e != nil || fi.Size() != int64(len(wal)) {
		t.Errorf("WAL was modified/truncated on scanner error: err=%v", e)
	}
}

// TestWALTruncateFailureSurfaces: if the torn tail cannot be cut off, Open must fail loudly.
func TestWALTruncateFailureSurfaces(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root ignores file modes")
	}
	dir := t.TempDir()
	sDir := filepath.Join(dir, "shard_00")
	if err := os.MkdirAll(sDir, 0o755); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(sDir, "shard.wal")
	if err := os.WriteFile(p, []byte(formatWALLine("P", "ok-1")+"P|torn|bad"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(p, 0o444); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(p, 0o644) })
	if s, err := OpenShardedMmapWAL(dir, 1); err == nil {
		s.Close()
		t.Fatalf("open succeeded although the torn tail could not be truncated")
	}
}

// walKeyAcceptable mirrors the documented rule independently of the implementation.
func walKeyAcceptable(k string) bool {
	return !strings.ContainsAny(k, "|\r\n") && len(k) <= 32<<10
}

// FuzzWALRoundTrip: every key the WAL accepts survives a restart; every key it refuses
// returns an error and leaves the others alone.
func FuzzWALRoundTrip(f *testing.F) {
	f.Add("愿", "光与爱", "温暖", "希望", "宇宙记忆", uint8(0))
	f.Add("星际疗愈", "生命之树", "a|b", "x\ny", "x\ry", uint8(5))
	f.Add("爱", "Alpha", "ALPHA", " pad ", "中文 key", uint8(0b10101))
	f.Add(strings.Repeat("长", 12000), strings.Repeat("k", 70000), "ok", "", "|", uint8(2))
	f.Add("a", "b", "c", "d", "e", uint8(0xff))
	f.Fuzz(func(t *testing.T, k1, k2, k3, k4, k5 string, mask uint8) {
		keys := []string{k1, k2, k3, k4, k5}
		dir := t.TempDir()
		s, err := OpenShardedMmapWAL(dir, 1)
		if err != nil {
			t.Fatal(err)
		}
		live := map[string]bool{}
		gone := map[string]bool{}
		for i, raw := range keys {
			k := strings.ToLower(strings.TrimSpace(raw))
			if k == "" {
				continue
			}
			err := s.PutDurable(raw, false)
			if walKeyAcceptable(k) {
				if err != nil {
					t.Fatalf("accepted-shape key %q refused: %v", abbrev(k), err)
				}
				live[k], gone[k] = true, false
			} else {
				if !errors.Is(err, ErrBadWALKey) {
					t.Fatalf("bad key %q: err=%v, want ErrBadWALKey", abbrev(k), err)
				}
			}
			if mask&(1<<uint(i)) != 0 && i > 0 {
				pk := strings.ToLower(strings.TrimSpace(keys[i-1]))
				if live[pk] {
					if err := s.ForgetDurable(keys[i-1], false); err != nil {
						t.Fatalf("forget %q: %v", abbrev(pk), err)
					}
					live[pk], gone[pk] = false, true
				}
			}
		}
		s = reopenWAL(t, s, dir, 1)
		defer s.Close()
		for k, want := range live {
			if _, ok := s.GetLockFree(k); ok != want {
				t.Fatalf("key %q live=%v after restart, want %v", abbrev(k), ok, want)
			}
		}
		for k := range gone {
			if !live[k] {
				if _, ok := s.GetLockFree(k); ok {
					t.Fatalf("forgotten key %q resurrected", abbrev(k))
				}
			}
		}
	})
}

func abbrev(k string) string {
	if len(k) > 40 {
		k = k[:40]
	}
	if !utf8.ValidString(k) {
		return fmt.Sprintf("%q", k)
	}
	return k
}
