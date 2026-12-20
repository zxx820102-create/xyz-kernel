package main

import (
	"syscall"
	"time"
)

// lockMCPAudit holds an unshared handle on a separate lock file while one MCP
// process appends; other processes wait. Windows closes the handle if the
// process dies. The file is left in place for the next append.
func lockMCPAudit(path string) (func(), error) {
	p, err := syscall.UTF16PtrFromString(path + ".lock")
	if err != nil {
		return nil, err
	}
	const sharingViolation = syscall.Errno(32)
	deadline := time.Now().Add(2 * time.Minute)
	for {
		h, err := syscall.CreateFile(p, syscall.GENERIC_READ|syscall.GENERIC_WRITE, 0, nil,
			syscall.OPEN_ALWAYS, syscall.FILE_ATTRIBUTE_NORMAL|syscall.FILE_FLAG_OPEN_REPARSE_POINT, 0)
		if err == nil {
			return func() { syscall.CloseHandle(h) }, nil
		}
		if err != sharingViolation || time.Now().After(deadline) {
			return nil, err
		}
		time.Sleep(5 * time.Millisecond)
	}
}
