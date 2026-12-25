package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime/debug"
	"strconv"
	"time"
)

const studioSessionFile = "studio.session.json"

type studioSession struct {
	URL   string `json:"url"`
	Token string `json:"token"`
	PID   int    `json:"pid"`
	Build string `json:"build,omitempty"`
}

func shouldAutoOpen(outTTY, noOpen bool) bool {
	if launchMode() {
		return true
	}
	if noOpen || os.Getenv("XYZ_MEMORY_NO_OPEN") == "1" {
		return false
	}
	if os.Getenv("XYZ_MEMORY_AUTO_OPEN") == "1" {
		return true
	}
	return outTTY
}

func writeStudioSession(dir, rawURL, tok string) {
	if dir == "" || rawURL == "" || tok == "" {
		return
	}
	b, _ := json.Marshal(studioSession{URL: rawURL, Token: tok, PID: os.Getpid(), Build: buildID()})
	_ = writePrivateBytes(filepath.Join(dir, studioSessionFile), b)
}

func tryReuseRunningStudio(dir string, out io.Writer, autoOpen bool) bool {
	p := filepath.Join(dir, studioSessionFile)
	b, err := os.ReadFile(p)
	if err != nil {
		return false
	}
	var s studioSession
	u, uErr := url.Parse(s.URL)
	if json.Unmarshal(b, &s) != nil || s.URL == "" || s.Token == "" {
		_ = os.Remove(p)
		return false
	}
	u, uErr = url.Parse(s.URL)
	if uErr != nil || !isLoopbackAddr(u.Host) {
		_ = os.Remove(p)
		return false
	}
	if s.Build != buildID() {
		c, err := net.DialTimeout("tcp", u.Host, time.Second)
		if err != nil {
			_ = os.Remove(p)
			return false
		}
		_ = c.Close()
		// Opening it would show the person the version they have just replaced.
		fmt.Fprintln(out, otherVersionOpen)
		return false
	}
	// An address that answers without reading the vault: a big one takes seconds,
	// and a second double-click must not open a second room meanwhile.
	probe := (&url.URL{Scheme: u.Scheme, Host: u.Host, Path: "/api/backup"}).String()
	req, err := http.NewRequest(http.MethodGet, probe, nil)
	if err != nil {
		return false
	}
	req.Header.Set("X-XYZ-Memory-Token", s.Token)
	resp, err := (&http.Client{Timeout: 3 * time.Second}).Do(req)
	if err != nil {
		_ = os.Remove(p)
		return false
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		_ = os.Remove(p)
		return false
	}
	return announceStudio(out, s.URL, "XYZ 主权记忆室已在运行（复用现有实例）：%s\n", launcherReused, autoOpen) || !openedByAI()
}

// reuseJustStarted is for two double-clicks in the same moment: the usual port
// is taken, by a room that has not written down yet that it is open.
func reuseJustStarted(dir string, out io.Writer, autoOpen bool) bool {
	for range 10 {
		if _, err := os.Stat(filepath.Join(dir, studioSessionFile)); err == nil {
			return tryReuseRunningStudio(dir, out, autoOpen)
		}
		time.Sleep(100 * time.Millisecond)
	}
	return false
}

// otherVersionOpen is candidate wording (候选措辞).
const otherVersionOpen = "另一个版本的记忆室还开着。这次另开一个新的；用的是同一份记忆，原来那个窗口可以关掉。\nAnother version of the memory room is still open. A new one is being opened; both use the same memory, and you can close the old window."

// buildID tells two builds of this program apart. Older versions wrote none.
func buildID() string {
	id := ""
	if info, ok := debug.ReadBuildInfo(); ok {
		for _, s := range info.Settings {
			if s.Key == "vcs.revision" || s.Key == "vcs.modified" {
				id += s.Value + " "
			}
		}
	}
	if exe, err := os.Executable(); err == nil {
		if fi, err := os.Stat(exe); err == nil {
			id += strconv.FormatInt(fi.Size(), 10)
		}
	}
	return id
}

// tryReuseOnPort is tryReuseRunningStudio for a port the person chose with --port: the
// running instance is reused only when it is the one on that very port.
func tryReuseOnPort(dir, listen string, out io.Writer, autoOpen bool) bool {
	b, err := os.ReadFile(filepath.Join(dir, studioSessionFile))
	var s studioSession
	if err != nil || json.Unmarshal(b, &s) != nil {
		return false
	}
	if u, err := url.Parse(s.URL); err != nil || u.Host != listen {
		return false
	}
	return tryReuseRunningStudio(dir, out, autoOpen)
}
