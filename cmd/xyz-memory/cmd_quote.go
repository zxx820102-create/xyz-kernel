package main

import (
	"errors"
	"runtime"
	"strings"
	"syscall"
)

// cmdQuote writes a program path so the person can paste it into the terminal they
// most likely have: a POSIX shell on macOS and Linux, PowerShell on Windows.
func cmdQuote(p string) string {
	if runtime.GOOS == "windows" {
		return winCmdQuote(p)
	}
	return shellQuote(p)
}

// winCmdQuote leaves a plain path bare (it runs the same in PowerShell and cmd.exe);
// a path with spaces or PowerShell punctuation needs the call operator, because a
// quoted string on its own is only a string in PowerShell, not a command.
func winCmdQuote(p string) string {
	if !strings.ContainsAny(p, " '&()[]{};,`$@#") {
		return p
	}
	return "& '" + strings.ReplaceAll(p, "'", "''") + "'"
}

// isAddrInUse reports a port already taken, on Unix (EADDRINUSE) and on Windows
// (WSAEADDRINUSE), where errors.Is(err, syscall.EADDRINUSE) is false.
func isAddrInUse(err error) bool {
	if errors.Is(err, syscall.EADDRINUSE) {
		return true
	}
	var en syscall.Errno
	return errors.As(err, &en) && en == 10048
}
