package main

import (
	"os"
	"path/filepath"
	"testing"
)

// Runs only on a real Windows: the system call must name a folder that exists.
func TestWindowsDesktopDir(t *testing.T) {
	p := desktopDir()
	if fi, err := os.Stat(p); !filepath.IsAbs(p) || err != nil || !fi.IsDir() {
		t.Fatalf("desktopDir() = %q, %v", p, err)
	}
}
