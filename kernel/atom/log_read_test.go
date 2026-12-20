package atom

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func TestLogReadSkipsBadLinesAndCurrent(t *testing.T) {
	p := filepath.Join(t.TempDir(), "r.jsonl")
	lines := []string{
		`{"id":"a","from":"x","to":"y","relation":"未知","nature":"假说"}`,
		`not json`,
		`{"id":"big","to":"` + strings.Repeat("x", maxLogLineBytes) + `"}`,
		`{"id":"b","from":"x","to":"z","relation":"未知","nature":"假说","supersedes":"a"}`,
		`{"id":"cut`,
	}
	if err := os.WriteFile(p, []byte(strings.Join(lines, "\n")), 0o600); err != nil {
		t.Fatal(err)
	}
	all, st, err := OpenLog(p).ReadAllWithStats()
	if err != nil || len(all) != 2 || st != (ReadStats{SkippedOversize: 1, SkippedTruncated: 1, SkippedCorrupt: 1}) {
		t.Fatalf("read n=%d stats=%+v err=%v", len(all), st, err)
	}
	if cur, err := OpenLog(p).Current(); err != nil || len(cur) != 1 || cur[0].ID != "b" {
		t.Fatalf("current=%+v err=%v", cur, err)
	}
	if all, err := OpenLog(filepath.Join(t.TempDir(), "none.jsonl")).ReadAll(); err != nil || all != nil {
		t.Fatalf("missing log: %v %v", all, err)
	}
}

func TestLockLogSerializes(t *testing.T) {
	p := filepath.Join(t.TempDir(), "l.jsonl")
	var mu sync.Mutex
	inside, maxInside := 0, 0
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			unlock, err := lockLog(p)
			if err != nil {
				t.Error(err)
				return
			}
			mu.Lock()
			inside++
			if inside > maxInside {
				maxInside = inside
			}
			mu.Unlock()
			mu.Lock()
			inside--
			mu.Unlock()
			unlock()
		}()
	}
	wg.Wait()
	if maxInside != 1 {
		t.Fatalf("lock let %d holders in", maxInside)
	}
}
