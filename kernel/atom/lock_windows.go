package atom

import (
	"os"
	"syscall"
	"unsafe"
)

var (
	modKernel32        = syscall.NewLazyDLL("kernel32.dll")
	procLockFileEx     = modKernel32.NewProc("LockFileEx")
	procUnlockFileEx   = modKernel32.NewProc("UnlockFileEx")
	lockFileHighOffset = uint32(0x7FFFFFFF)
)

// openLockFile opens (creating if needed) the log for locking with FILE_SHARE_DELETE in the share mode.
// os.OpenFile on Windows shares only read and write, and while any handle without FILE_SHARE_DELETE is
// open, Windows refuses to rename or delete the file ("being used by another process"). The lock handle
// stays open for as long as a writer holds the lock or waits for it, so without FILE_SHARE_DELETE nobody
// could move the log aside (mv to a backup, editor save, git checkout) while a writer waits, and the
// replace-and-relock path in lockLog (lock.go) would behave differently from Unix. With it, a rename
// while writers wait goes through as on Unix, and the waiters notice the path now names another file and
// lock again. The short-lived handles that read and append under the lock (log_read.go, log.go) keep
// os.OpenFile's share mode, so a rename that lands exactly while they are open is refused instead.
func openLockFile(path string) (*os.File, error) {
	p, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return nil, &os.PathError{Op: "open", Path: path, Err: err}
	}
	h, err := syscall.CreateFile(p,
		syscall.GENERIC_READ|syscall.GENERIC_WRITE,
		syscall.FILE_SHARE_READ|syscall.FILE_SHARE_WRITE|syscall.FILE_SHARE_DELETE,
		nil, syscall.OPEN_ALWAYS, syscall.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		return nil, &os.PathError{Op: "open", Path: path, Err: err}
	}
	return os.NewFile(uintptr(h), path), nil
}

// lockLogOnce takes an exclusive LockFileEx on the log file itself (every path to it shares the lock).
// Windows byte-range locks are mandatory, so the locked byte sits far beyond any real end of file (offset
// 0x7FFFFFFF00000000) where no read or write ever goes. The unlock calls UnlockFileEx before closing the
// handle: a lock left to the close is released only "when the system has resources", which could keep a
// next writer (or a waiter that has to lock again after a replace) waiting for no reason. Process death
// releases it too.
func lockLogOnce(path string) (func(), os.FileInfo, error) {
	f, fi, err := openLockTarget(path)
	if err != nil {
		return nil, nil, err
	}
	unlockProc := lockProcess(fi)
	const lockfileExclusiveLock = 0x2
	ol := syscall.Overlapped{OffsetHigh: lockFileHighOffset}
	if r, _, e := procLockFileEx.Call(f.Fd(), lockfileExclusiveLock, 0, 1, 0, uintptr(unsafe.Pointer(&ol))); r == 0 {
		unlockProc()
		f.Close()
		return nil, nil, e
	}
	return func() {
		uol := syscall.Overlapped{OffsetHigh: lockFileHighOffset}
		procUnlockFileEx.Call(f.Fd(), 0, 1, 0, uintptr(unsafe.Pointer(&uol)))
		f.Close()
		unlockProc()
	}, fi, nil
}
