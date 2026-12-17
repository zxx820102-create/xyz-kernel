//go:build windows

package kernel

import (
	"fmt"
	"path/filepath"
	"syscall"
	"unsafe"
)

// Windows ACL 层：只用标准库 syscall 调 advapi32（0 外部依赖）。advapi32 属 KnownDLLs，
// 加载时总是取系统目录里的那份，不会被程序目录里的同名文件顶替。

var (
	advapi32                 = syscall.NewLazyDLL("advapi32.dll")
	procConvertStringSD      = advapi32.NewProc("ConvertStringSecurityDescriptorToSecurityDescriptorW")
	procConvertSDToString    = advapi32.NewProc("ConvertSecurityDescriptorToStringSecurityDescriptorW")
	procGetSDDacl            = advapi32.NewProc("GetSecurityDescriptorDacl")
	procSetNamedSecurityInfo = advapi32.NewProc("SetNamedSecurityInfoW")
	procGetNamedSecurityInfo = advapi32.NewProc("GetNamedSecurityInfoW")
)

const (
	sddlRevision1                = 1
	seFileObject                 = 1
	ownerSecurityInformation     = 0x1
	daclSecurityInformation      = 0x4
	protectedDaclSecurityInfo    = 0x80000000 // 不再继承父目录的 ACE
	errorSuccess                 = 0
	objectInheritContainerInhrit = "OICI"
)

func platformACLBackend() ACLBackend {
	return ACLBackend{Restrict: winRestrictOwnerOnly, Inspect: winInspect}
}

func winCurrentUserSID() (string, error) {
	tok, err := syscall.OpenCurrentProcessToken()
	if err != nil {
		return "", fmt.Errorf("OpenCurrentProcessToken: %w", err)
	}
	defer tok.Close()
	tu, err := tok.GetTokenUser()
	if err != nil {
		return "", fmt.Errorf("GetTokenUser: %w", err)
	}
	return tu.User.Sid.String()
}

// winRestrictOwnerOnly 把 DACL 换成“受保护、只含当前用户完全控制”。目录的 ACE 带 OICI，子项继承。
func winRestrictOwnerOnly(path string, isDir bool) error {
	sid, err := winCurrentUserSID()
	if err != nil {
		return err
	}
	inherit := ""
	if isDir {
		inherit = objectInheritContainerInhrit
	}
	return winSetSDDL(path, "D:P(A;"+inherit+";FA;;;"+sid+")")
}

// winSetSDDL 用 SDDL 里的 DACL 替换 path 的 DACL（始终标成受保护）。
func winSetSDDL(path, sddl string) error {
	abs, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	name, err := syscall.UTF16PtrFromString(abs)
	if err != nil {
		return err
	}
	s16, err := syscall.UTF16PtrFromString(sddl)
	if err != nil {
		return err
	}
	var sd unsafe.Pointer
	r, _, e := procConvertStringSD.Call(uintptr(unsafe.Pointer(s16)), sddlRevision1, uintptr(unsafe.Pointer(&sd)), 0)
	if r == 0 {
		return fmt.Errorf("ConvertStringSecurityDescriptorToSecurityDescriptor: %w", e)
	}
	defer syscall.LocalFree(syscall.Handle(uintptr(sd)))
	var present, defaulted uint32
	var dacl unsafe.Pointer
	r, _, e = procGetSDDacl.Call(uintptr(sd), uintptr(unsafe.Pointer(&present)), uintptr(unsafe.Pointer(&dacl)), uintptr(unsafe.Pointer(&defaulted)))
	if r == 0 || present == 0 {
		return fmt.Errorf("GetSecurityDescriptorDacl: %v", e)
	}
	// SetNamedSecurityInfoW 直接返回错误码（不走 GetLastError）。
	r, _, _ = procSetNamedSecurityInfo.Call(uintptr(unsafe.Pointer(name)), seFileObject,
		daclSecurityInformation|protectedDaclSecurityInfo, 0, 0, uintptr(dacl), 0)
	if r != errorSuccess {
		return fmt.Errorf("SetNamedSecurityInfo: %w", syscall.Errno(r))
	}
	return nil
}

// winInspect 返回 path 的属主+DACL（SDDL 文本）与当前用户 SID。
func winInspect(path string) (string, string, error) {
	sid, err := winCurrentUserSID()
	if err != nil {
		return "", "", err
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", "", err
	}
	name, err := syscall.UTF16PtrFromString(abs)
	if err != nil {
		return "", "", err
	}
	var sd unsafe.Pointer
	r, _, _ := procGetNamedSecurityInfo.Call(uintptr(unsafe.Pointer(name)), seFileObject,
		ownerSecurityInformation|daclSecurityInformation, 0, 0, 0, 0, uintptr(unsafe.Pointer(&sd)))
	if r != errorSuccess {
		return "", "", fmt.Errorf("GetNamedSecurityInfo: %w", syscall.Errno(r))
	}
	defer syscall.LocalFree(syscall.Handle(uintptr(sd)))
	var str *uint16
	r, _, e := procConvertSDToString.Call(uintptr(sd), sddlRevision1,
		ownerSecurityInformation|daclSecurityInformation, uintptr(unsafe.Pointer(&str)), 0)
	if r == 0 {
		return "", "", fmt.Errorf("ConvertSecurityDescriptorToStringSecurityDescriptor: %w", e)
	}
	defer syscall.LocalFree(syscall.Handle(uintptr(unsafe.Pointer(str))))
	n := 0
	for *(*uint16)(unsafe.Add(unsafe.Pointer(str), 2*n)) != 0 {
		n++
	}
	return syscall.UTF16ToString(unsafe.Slice(str, n)), sid, nil
}
