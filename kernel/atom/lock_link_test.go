package atom

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

func linkedLog(t *testing.T, linkFn func(string, string) error) (real, link string) {
	t.Helper()
	dir := t.TempDir()
	real, link = filepath.Join(dir, "real.jsonl"), filepath.Join(dir, "link.jsonl")
	if err := os.WriteFile(real, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := linkFn(real, link); err != nil {
		t.Skipf("cannot link: %v", err)
	}
	return real, link
}

var linkKinds = map[string]func(string, string) error{"symlink": os.Symlink, "hardlink": os.Link}

// REVIEW-ATOM1-2 (claude-drain rev2): the lock was path+".lock", so a log reached through a symlink or a
// hard link had two lock files and writers on the two paths did not exclude each other.
func TestLockLogSameFileThroughLinks(t *testing.T) {
	for name, fn := range linkKinds {
		t.Run(name, func(t *testing.T) {
			real, link := linkedLog(t, fn)
			unlock, err := lockLog(real)
			if err != nil {
				t.Fatal(err)
			}
			got := make(chan func(), 1)
			go func() {
				u, err := lockLog(link)
				if err != nil {
					t.Error(err)
					u = func() {}
				}
				got <- u
			}()
			var u func()
			select {
			case u = <-got:
				t.Errorf("lock through the %s was granted while the real path was locked", name)
			case <-time.After(200 * time.Millisecond):
			}
			unlock()
			if u == nil {
				select {
				case u = <-got:
				case <-time.After(5 * time.Second):
					t.Fatalf("lock through the %s never granted after unlock", name)
				}
			}
			u()
		})
	}
}

// The reviewer's counter-example: 8 writers alternating between the two paths, 30 rounds, same new ID.
func TestLogLinkedPathsNoDuplicate(t *testing.T) {
	for name, fn := range linkKinds {
		t.Run(name, func(t *testing.T) { linkedNoDuplicate(t, name, fn) })
	}
}

func linkedNoDuplicate(t *testing.T, name string, fn func(string, string) error) {
	real, link := linkedLog(t, fn)
	for round := 0; round < 30; round++ {
		id := "r" + strings.Repeat("x", round)
		start := make(chan struct{})
		var wg sync.WaitGroup
		for i := 0; i < 8; i++ {
			p := real
			if i%2 == 1 {
				p = link
			}
			wg.Add(1)
			go func(p string) {
				defer wg.Done()
				<-start
				_ = OpenLog(p).Append(Atom{ID: id, From: "a", To: "b", Relation: "未知", Nature: "假说"})
			}(p)
		}
		close(start)
		wg.Wait()
		all, err := OpenLog(real).ReadAll()
		if err != nil {
			t.Fatal(err)
		}
		n := 0
		for _, a := range all {
			if a.ID == id {
				n++
			}
		}
		if n != 1 {
			t.Fatalf("%s round %d: id %q landed %d times", name, round, id, n)
		}
	}
}

// The same through a second process: only a lock on the log file itself (one inode) is shared with it.
func TestLockLogCrossProcessThroughLink(t *testing.T) {
	if p := os.Getenv("ATOM_LOCK_LINK_CHILD"); p != "" {
		unlock, err := lockLog(p)
		if err != nil {
			os.Exit(3)
		}
		unlock()
		os.Exit(0)
	}
	if runtime.GOOS == "js" || runtime.GOOS == "wasip1" {
		t.Skip("no subprocesses")
	}
	for name, fn := range linkKinds {
		t.Run(name, func(t *testing.T) {
			real, link := linkedLog(t, fn)
			unlock, err := lockLog(real)
			if err != nil {
				t.Fatal(err)
			}
			c := exec.Command(os.Args[0], "-test.run=^TestLockLogCrossProcessThroughLink$")
			c.Env = append(os.Environ(), "ATOM_LOCK_LINK_CHILD="+link)
			if err := c.Start(); err != nil {
				unlock()
				t.Fatal(err)
			}
			done := make(chan error, 1)
			go func() { done <- c.Wait() }()
			select {
			case err := <-done:
				t.Errorf("child locked the %s while the parent held the real path (exit %v)", name, err)
				unlock()
				return
			case <-time.After(500 * time.Millisecond):
			}
			unlock()
			select {
			case err := <-done:
				if err != nil {
					t.Errorf("child: %v", err)
				}
			case <-time.After(10 * time.Second):
				t.Fatalf("child never got the lock through the %s", name)
			}
		})
	}
}
