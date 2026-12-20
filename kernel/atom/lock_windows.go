package atom

import (
	"os"
	"syscall"
	"unsafe"
)

var procLockFileEx = syscall.NewLazyDLL("kernel32.dll").NewProc("LockFileEx")

// lockLog takes an exclusive LockFileEx on path+".lock"; closing the handle (or process death) releases it.
func lockLog(path string) (func(), error) {
	unlockProc := lockProcess(path)
	f, err := os.OpenFile(path+".lock", os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		unlockProc()
		return nil, err
	}
	const lockfileExclusiveLock = 0x2
	var ol syscall.Overlapped
	if r, _, e := procLockFileEx.Call(f.Fd(), lockfileExclusiveLock, 0, 1, 0, uintptr(unsafe.Pointer(&ol))); r == 0 {
		f.Close()
		unlockProc()
		return nil, e
	}
	return func() { f.Close(); unlockProc() }, nil
}
