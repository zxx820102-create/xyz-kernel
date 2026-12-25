//go:build !windows

package main

import (
	"os"
	"path/filepath"
	"runtime"
)

// desktopDir is the person's desktop folder, or "" when there is none.
func desktopDir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	conf := []byte(nil)
	if cfg, err := os.UserConfigDir(); err == nil && runtime.GOOS != "darwin" {
		conf, _ = os.ReadFile(filepath.Join(cfg, "user-dirs.dirs"))
	}
	return xdgDesktop(string(conf), home)
}
