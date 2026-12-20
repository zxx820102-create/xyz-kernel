//go:build darwin || dragonfly || freebsd || linux || netbsd || openbsd

package atom

import (
	"errors"
	"syscall"
)

// lockLog takes an exclusive flock on the log file itself (same inode for every path to it). It must be
// flock, not fcntl: the log is opened and closed again while the lock is held, and closing any descriptor
// drops a process's fcntl locks, while a flock belongs to this open file only. The OS drops it when the
// process dies.
func lockLog(path string) (func(), error) {
	f, fi, err := openLockTarget(path)
	if err != nil {
		return nil, err
	}
	unlockProc := lockProcess(fi)
	for {
		err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX)
		if !errors.Is(err, syscall.EINTR) {
			break
		}
	}
	if err != nil {
		unlockProc()
		f.Close()
		return nil, err
	}
	return func() { f.Close(); unlockProc() }, nil
}
