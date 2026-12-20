package atom

import (
	"syscall"
	"unsafe"
)

var procLockFileEx = syscall.NewLazyDLL("kernel32.dll").NewProc("LockFileEx")

// lockLog takes an exclusive LockFileEx on the log file itself (every path to it shares the lock); closing
// the handle (or process death) releases it. Windows byte-range locks are mandatory, so the locked byte
// sits far beyond any real end of file (offset 0x7FFFFFFF00000000) where no read or write ever goes.
func lockLog(path string) (func(), error) {
	f, fi, err := openLockTarget(path)
	if err != nil {
		return nil, err
	}
	unlockProc := lockProcess(fi)
	const lockfileExclusiveLock = 0x2
	ol := syscall.Overlapped{OffsetHigh: 0x7FFFFFFF}
	if r, _, e := procLockFileEx.Call(f.Fd(), lockfileExclusiveLock, 0, 1, 0, uintptr(unsafe.Pointer(&ol))); r == 0 {
		unlockProc()
		f.Close()
		return nil, e
	}
	return func() { f.Close(); unlockProc() }, nil
}
