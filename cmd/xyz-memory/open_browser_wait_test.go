package main

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// The opener found no browser and says so by its exit code: the window must not
// go on claiming the page is opening.
func TestBrowserThatDidNotOpenIsAnError(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("uses a stand-in for xdg-open")
	}
	dir := t.TempDir()
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	for code, wantErr := range map[string]bool{"0": false, "3": true} {
		if err := os.WriteFile(filepath.Join(dir, "xdg-open"), []byte("#!/bin/sh\nexit "+code+"\n"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := launchLocalBrowser("http://127.0.0.1:1/"); (err != nil) != wantErr {
			t.Errorf("exit %s: %v", code, err)
		}
	}
}
