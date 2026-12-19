package main

import (
	"os"
	"path/filepath"
	"syscall"
)

// A new, unshared handle with delete-on-close also releases on process death.
// Never open an existing file for deletion.
func lockForget(dir string) (*os.File, error) {
	name := filepath.Join(dir, ".xyz-forget.lock")
	p, err := syscall.UTF16PtrFromString(name)
	if err != nil {
		return nil, errPublish
	}
	const deleteOnClose = 0x04000000
	h, err := syscall.CreateFile(p, syscall.GENERIC_WRITE, 0, nil, syscall.CREATE_NEW, deleteOnClose, 0)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, err
		}
		return nil, errForgetBusy
	}
	return os.NewFile(uintptr(h), name), nil
}
