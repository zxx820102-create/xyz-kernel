//go:build unix

package kernel

import (
	"os"
	"syscall"
)

func mapFileReadOnly(f *os.File, size int) ([]byte, bool, error) {
	data, err := syscall.Mmap(int(f.Fd()), 0, size, syscall.PROT_READ, syscall.MAP_SHARED)
	if err != nil {
		return nil, false, err
	}
	return data, true, nil
}

func unmapFileReadOnly(data []byte, isMapped bool) error {
	if isMapped && data != nil {
		return syscall.Munmap(data)
	}
	return nil
}
