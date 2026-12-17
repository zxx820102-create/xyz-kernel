//go:build unix

package main

import "syscall"

// softFdLimit 返回本进程打开文件数（fd）的软上限。读不出来就报 false。
// Go 1.19 起启动时会把软上限抬到硬上限，所以这里读到的是抬过之后的值。
func softFdLimit() (uint64, bool) {
	var r syscall.Rlimit
	if err := syscall.Getrlimit(syscall.RLIMIT_NOFILE, &r); err != nil {
		return 0, false
	}
	return uint64(r.Cur), true
}
