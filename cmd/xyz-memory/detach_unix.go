//go:build !windows

package main

import (
	"os/exec"
	"syscall"
)

// detach lets a started program live on when the one that started it ends.
func detach(cmd *exec.Cmd) { cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true} }
