package atom

import (
	"errors"
	"os"
	"sync"
)

type procLock struct {
	fi os.FileInfo
	mu sync.Mutex
}

var (
	procLocksMu sync.Mutex
	procLocks   []*procLock // one per distinct file, matched with os.SameFile
)

// lockProcess serializes lockers of the same file inside one process. Files are matched with os.SameFile,
// so every path to one log (symlinks, hard links, relative or absolute) shares one mutex.
func lockProcess(fi os.FileInfo) func() {
	procLocksMu.Lock()
	var pl *procLock
	for _, p := range procLocks {
		if os.SameFile(p.fi, fi) {
			pl = p
			break
		}
	}
	if pl == nil {
		pl = &procLock{fi: fi}
		procLocks = append(procLocks, pl)
	}
	procLocksMu.Unlock()
	pl.mu.Lock()
	return pl.mu.Unlock
}

// maxRelock bounds how often lockLog starts over because the log was replaced while it waited.
const maxRelock = 100

// lockLog locks the log at path (lockLogOnce is per platform). The lock sits on the file, not the path, so
// when the log is replaced by rename (editor save, git checkout, mv to a backup) a writer that was waiting
// gets the lock on the old file while a newcomer locks the new one. So once the lock is granted, the path
// must still name the locked file; if not, let go and lock again. Not covered: the log being replaced
// while the lock is held; the holder then writes to whatever the path names when it opens it.
func lockLog(path string) (func(), error) {
	for i := 0; i < maxRelock; i++ {
		unlock, fi, err := lockLogOnce(path)
		if err != nil {
			return nil, err
		}
		if cur, err := os.Stat(path); err == nil && os.SameFile(cur, fi) {
			return unlock, nil
		}
		unlock()
	}
	return nil, errors.New("atom: log file kept being replaced while waiting for its lock")
}

// openLockTarget opens (creating if needed) the log file itself. The lock is taken on this file, not on a
// path+".lock" sidecar, so a log reached through a symlink or a hard link is still one lock.
func openLockTarget(path string) (*os.File, os.FileInfo, error) {
	f, err := openLockFile(path) // per platform: lock_open.go, lock_windows.go
	if err != nil {
		return nil, nil, err
	}
	fi, err := f.Stat()
	if err != nil {
		f.Close()
		return nil, nil, err
	}
	return f, fi, nil
}
