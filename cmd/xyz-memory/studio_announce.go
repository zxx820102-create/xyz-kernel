package main

import (
	"errors"
	"fmt"
	"io"
)

// announceStudio keeps the token URL off the screen in launch mode (RED P1-4).
// In launch mode it opens first, then prints exactly one line that matches the result.
// It reports whether the person has something to look at: a page or a link.
func announceStudio(out io.Writer, url, cliLine, launchLine string, autoOpen bool) bool {
	if !launchMode() {
		fmt.Fprintf(out, cliLine, url)
		if autoOpen {
			_ = openBrowserFn(url)
		}
		return true
	}
	if autoOpen && openBrowserFn(url) == nil {
		fmt.Fprintln(out, launchLine)
		return true
	}
	fmt.Fprintln(out, launcherOpenFailed())
	return false
}

var (
	errNoBrowser = errors.New("no browser could be opened")
	errReused    = errors.New("the room that was just opened is shown instead")
)
