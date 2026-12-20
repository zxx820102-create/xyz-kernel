package atom

import (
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

// openLockTarget opens (creating if needed) the log file itself. The lock is taken on this file, not on a
// path+".lock" sidecar, so a log reached through a symlink or a hard link is still one lock.
func openLockTarget(path string) (*os.File, os.FileInfo, error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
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
