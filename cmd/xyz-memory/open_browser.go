package main

import (
	"os/exec"
	"runtime"
	"strings"
	"time"
)

// openBrowserFn is overridden in unit tests to verify auto-open behavior without spawning a browser.
var openBrowserFn = launchLocalBrowser

func browserCommand(goos, url string) (*exec.Cmd, error) {
	if !strings.HasPrefix(url, "http://127.0.0.1:") && !strings.HasPrefix(url, "http://localhost:") {
		return nil, errLoopback
	}
	switch goos {
	case "darwin":
		return exec.Command("open", url), nil
	case "windows":
		return exec.Command("rundll32", "url.dll,FileProtocolHandler", url), nil
	default:
		return exec.Command("xdg-open", url), nil
	}
}

func launchLocalBrowser(url string) error {
	cmd, err := browserCommand(runtime.GOOS, url)
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	// The opener ends at once, and says whether it found a browser. One that runs
	// on is the browser itself.
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case err := <-done:
		return err
	case <-time.After(browserWait):
		return nil
	}
}

const browserWait = time.Second // the page waits this long at most: serving starts right after
