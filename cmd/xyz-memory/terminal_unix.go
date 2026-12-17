//go:build darwin || linux

package main

import (
	"os"
	"syscall"
	"unsafe"
)

// A generic character device (e.g. /dev/null) is not enough. Ask the
// operating system for the terminal window attached to this descriptor.
func terminal(f *os.File) bool {
	var size [4]uint16
	_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, f.Fd(), syscall.TIOCGWINSZ, uintptr(unsafe.Pointer(&size)))
	return errno == 0
}
