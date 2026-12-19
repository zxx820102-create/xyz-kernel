package main

import (
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"unsafe"
)

var setForgetFileInfo = syscall.NewLazyDLL("kernel32.dll").NewProc("SetFileInformationByHandle")

// The unshared handle owns the lock. OPEN_ALWAYS also acquires an empty
// marker left by a power loss, without truncating anything at that path.
func lockForget(dir string) (*os.File, error) {
	name := filepath.Join(dir, ".xyz-forget.lock")
	p, err := syscall.UTF16PtrFromString(name)
	if err != nil {
		return nil, errPublish
	}
	const deleteAccess = 0x00010000
	const sharingViolation = syscall.Errno(32)
	const deletePending = syscall.Errno(303)
	h, err := syscall.CreateFile(p, syscall.GENERIC_READ|syscall.GENERIC_WRITE|deleteAccess,
		0, nil, syscall.OPEN_ALWAYS, syscall.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, err
		}
		if err == sharingViolation || err == deletePending {
			return nil, errForgetBusy
		}
		// A pending deletion can also look like a permissions failure.
		if err == syscall.ERROR_ACCESS_DENIED {
			return nil, fmt.Errorf("%w or Windows denied access to .xyz-forget.lock", errForgetBusy)
		}
		return nil, errPublish
	}
	// Validate and mark the same handle. DELETE_ON_CLOSE at open time would
	// also delete an unrelated file before we could check its identity.
	var info syscall.ByHandleFileInformation
	if syscall.GetFileInformationByHandle(h, &info) != nil ||
		info.FileAttributes&(syscall.FILE_ATTRIBUTE_DIRECTORY|syscall.FILE_ATTRIBUTE_REPARSE_POINT) != 0 ||
		info.FileSizeHigh != 0 || info.FileSizeLow != 0 || info.NumberOfLinks != 1 {
		syscall.CloseHandle(h)
		return nil, errPrivate
	}
	const fileDispositionInfo = 4
	disposition := struct{ DeleteFile byte }{1} // FILE_DISPOSITION_INFO
	ok, _, _ := setForgetFileInfo.Call(uintptr(h), fileDispositionInfo,
		uintptr(unsafe.Pointer(&disposition)), unsafe.Sizeof(disposition))
	if ok == 0 {
		syscall.CloseHandle(h)
		return nil, errPublish
	}
	return os.NewFile(uintptr(h), name), nil
}
