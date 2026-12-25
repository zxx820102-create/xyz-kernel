package main

import (
	"syscall"
	"unsafe"
)

var (
	knownFolderPath = syscall.NewLazyDLL("shell32.dll").NewProc("SHGetKnownFolderPath")
	taskMemFree     = syscall.NewLazyDLL("ole32.dll").NewProc("CoTaskMemFree")
	folderDesktop   = syscall.GUID{Data1: 0xB4BFCC3A, Data2: 0xDB2C, Data3: 0x424C, Data4: [8]byte{0xB0, 0x29, 0x7F, 0xE9, 0x9A, 0x87, 0xC6, 0x41}}
)

// desktopDir asks Windows where the desktop is, or "" when it will not say: with OneDrive
// it is often not %USERPROFILE%\Desktop.
func desktopDir() string {
	var p *uint16
	hr, _, _ := knownFolderPath.Call(uintptr(unsafe.Pointer(&folderDesktop)), 0, 0, uintptr(unsafe.Pointer(&p)))
	if p == nil {
		return ""
	}
	defer taskMemFree.Call(uintptr(unsafe.Pointer(p)))
	if hr != 0 {
		return ""
	}
	return syscall.UTF16ToString((*[1 << 15]uint16)(unsafe.Pointer(p))[:])
}
