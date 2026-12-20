//go:build darwin || dragonfly || freebsd || linux || netbsd || openbsd

package atom

import (
	"errors"
	"os"
	"syscall"
)

// lockLog takes an exclusive flock on path+".lock". The OS drops it when the process dies.
func lockLog(path string) (func(), error) {
	unlockProc := lockProcess(path)
	f, err := os.OpenFile(path+".lock", os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		unlockProc()
		return nil, err
	}
	for {
		err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX)
		if !errors.Is(err, syscall.EINTR) {
			break
		}
	}
	if err != nil {
		f.Close()
		unlockProc()
		return nil, err
	}
	return func() { f.Close(); unlockProc() }, nil
}
