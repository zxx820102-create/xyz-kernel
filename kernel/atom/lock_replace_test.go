package atom

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

// REVIEW-ATOM1-3 (claude-drain rev3r) 必改 1: the lock sits on the log file itself, so once the log is
// replaced by rename (editor save, git checkout, mv to a backup), a writer that was already waiting locks
// the old inode while a newcomer locks the new one; both are let through and both write the new file.
// After the lock is granted, the path must still name the locked file, otherwise lock again.

func replaceLog(t *testing.T, p string) {
	t.Helper()
	if err := os.Rename(p, p+".old"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, nil, 0o600); err != nil {
		t.Fatal(err)
	}
}

// Deterministic: a waiter that started before the replace must end up excluding a newcomer on the new file.
func TestLockLogWaiterRelocksAfterReplace(t *testing.T) {
	p := filepath.Join(t.TempDir(), "atoms.jsonl")
	if err := os.WriteFile(p, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	hold, err := lockLog(p)
	if err != nil {
		t.Fatal(err)
	}
	waiter := make(chan func(), 1)
	go func() {
		u, err := lockLog(p) // opens the old inode, then waits
		if err != nil {
			t.Error(err)
			u = func() {}
		}
		waiter <- u
	}()
	time.Sleep(100 * time.Millisecond)
	replaceLog(t, p)
	hold()
	var wu func()
	select {
	case wu = <-waiter:
	case <-time.After(5 * time.Second):
		t.Fatal("waiter never got the lock after the holder released it")
	}
	newcomer := make(chan func(), 1)
	go func() {
		u, err := lockLog(p) // opens the new inode
		if err != nil {
			t.Error(err)
			u = func() {}
		}
		newcomer <- u
	}()
	var nu func()
	select {
	case nu = <-newcomer:
		t.Errorf("newcomer locked the replaced log while the waiter held it: the waiter's lock is on the old file")
	case <-time.After(200 * time.Millisecond):
	}
	wu()
	if nu == nil {
		select {
		case nu = <-newcomer:
		case <-time.After(5 * time.Second):
			t.Fatal("newcomer never got the lock after the waiter released it")
		}
	}
	nu()
}

// The reviewer's counter-example TestR3ReplaceOverlapDup, as an assertion: hold the lock, 4 writers wait,
// mv the log away and create a new one, release 4 more writers, then let go. 50 rounds; the same new ID
// must land at most once in the new log (before the fix: 15/50 rounds had two lines).
func TestLogReplacedWhileWaitingNoDuplicate(t *testing.T) {
	dupRounds := 0
	for round := 0; round < 50; round++ {
		p := filepath.Join(t.TempDir(), "atoms.jsonl")
		if err := os.WriteFile(p, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		hold, err := lockLog(p)
		if err != nil {
			t.Fatal(err)
		}
		id := fmt.Sprintf("r%d", round)
		var wg sync.WaitGroup
		app := func() {
			defer wg.Done()
			_ = OpenLog(p).Append(Atom{ID: id, From: "a", To: "b", Relation: "未知", Nature: "假说"})
		}
		for i := 0; i < 4; i++ {
			wg.Add(1)
			go app()
		}
		time.Sleep(50 * time.Millisecond)
		replaceLog(t, p)
		start := make(chan struct{})
		for i := 0; i < 4; i++ {
			wg.Add(1)
			go func() { <-start; app() }()
		}
		close(start)
		hold()
		wg.Wait()
		all, err := OpenLog(p).ReadAll()
		if err != nil {
			t.Fatal(err)
		}
		n := 0
		for _, a := range all {
			if a.ID == id {
				n++
			}
		}
		if n > 1 {
			dupRounds++
		}
	}
	if dupRounds > 0 {
		t.Errorf("same ID written twice to the replaced log in %d/50 rounds", dupRounds)
	}
}
