package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"time"
)

const studioSessionFile = "studio.session.json"

type studioSession struct {
	URL   string `json:"url"`
	Token string `json:"token"`
	PID   int    `json:"pid"`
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
	b, _ := json.Marshal(studioSession{URL: rawURL, Token: tok, PID: os.Getpid()})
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
	probe := (&url.URL{Scheme: u.Scheme, Host: u.Host, Path: "/api/efficiency"}).String()
	req, err := http.NewRequest(http.MethodGet, probe, nil)
	if err != nil {
		return false
	}
	req.Header.Set("X-XYZ-Memory-Token", s.Token)
	resp, err := (&http.Client{Timeout: 400 * time.Millisecond}).Do(req)
	if err != nil {
		_ = os.Remove(p)
		return false
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		_ = os.Remove(p)
		return false
	}
	announceStudio(out, s.URL, "XYZ 主权记忆室已在运行（复用现有实例）：%s\n", launcherReused, autoOpen)
	return true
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
