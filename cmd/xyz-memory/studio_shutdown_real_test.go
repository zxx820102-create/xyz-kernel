package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

// A real listening Studio (not a recorder): start an import, hold it half-sent, press
// stop, then finish the import. The import must come back 200 with everything written,
// and serve must return nil only after that (PR #52 review, must-fix 1 and 3).
func TestStudioStopWaitsForRunningImport(t *testing.T) {
	t.Setenv(launcherEnv, "")
	setTestHome(t)
	base, err := defaultMemoryDir()
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(base, "vault")
	key := [32]byte{52}
	var out bytes.Buffer
	srv, ln, err := listenStudioAt(dir, key, "127.0.0.1:0", false, &out, false)
	if err != nil {
		t.Fatal(err)
	}
	served := make(chan error, 1)
	var serveOut bytes.Buffer
	go func() { served <- serveUntilDrained(srv, ln, dir, &serveOut) }()
	defer func() { _ = srv.Close() }()

	addr := ln.Addr().String()
	origin := "http://" + addr
	tok := regexp.MustCompile("token=([0-9a-f]+)").FindStringSubmatch(out.String())
	if tok == nil {
		t.Fatalf("no token in start output: %q", out.String())
	}
	ck := &http.Cookie{Name: studioCookieName, Value: tok[1]}
	post := func(path string, body io.Reader) (*http.Response, error) {
		req, _ := http.NewRequest(http.MethodPost, origin+path, body)
		req.AddCookie(ck)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", origin)
		return (&http.Client{Timeout: 20 * time.Second, Transport: &http.Transport{DisableKeepAlives: true}}).Do(req)
	}

	payload, _ := json.Marshal(map[string]string{"source": "text", "filename": "note.md", "content": strings.Repeat("stop must not lose this line. ", 200)})
	half := len(payload) / 2
	pr, pw := io.Pipe()
	type result struct {
		code int
		body string
		err  error
	}
	imported := make(chan result, 1)
	go func() {
		resp, err := post("/api/import", pr)
		if err != nil {
			imported <- result{err: err}
			return
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		imported <- result{code: resp.StatusCode, body: string(b)}
	}()
	if _, err := pw.Write(payload[:half]); err != nil {
		t.Fatal(err)
	}
	time.Sleep(300 * time.Millisecond) // the handler is now inside the import request

	resp, err := post("/api/shutdown", strings.NewReader("{}"))
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("shutdown: %v %v", resp, err)
	}
	resp.Body.Close()

	// Shutdown closes the listener first; wait for that, so we know the stop has started.
	deadline := time.Now().Add(5 * time.Second)
	for {
		c, err := net.DialTimeout("tcp", addr, 200*time.Millisecond)
		if err != nil {
			break
		}
		c.Close()
		if time.Now().After(deadline) {
			t.Fatal("server kept listening after the stop button")
		}
		time.Sleep(50 * time.Millisecond)
	}
	select {
	case err := <-served:
		t.Fatalf("serve returned (%v) while an import was still running: the program would exit and lose it", err)
	case r := <-imported:
		t.Fatalf("import ended before it was finished: %+v", r)
	case <-time.After(400 * time.Millisecond):
	}

	if _, err := pw.Write(payload[half:]); err != nil {
		t.Fatal(err)
	}
	pw.Close()
	r := <-imported
	if r.err != nil || r.code != http.StatusOK || !strings.Contains(r.body, "\"added\"") {
		t.Fatalf("import cut off by the stop: %+v", r)
	}
	select {
	case err := <-served:
		if err != nil {
			t.Fatalf("serve after stop = %v, want nil", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("serve did not return after the import finished")
	}
	byID, _, _, err := loadAllVolumeRecords(dir, key)
	if err != nil || len(byID) == 0 {
		t.Fatalf("nothing in the vault after stop: n=%d err=%v", len(byID), err)
	}
	if s := serveOut.String(); !strings.Contains(s, "start") && !strings.Contains(s, "图标") || !strings.Contains(s, "已安全关闭") {
		t.Fatalf("terminal was not told how to start again: %q", s)
	}
}

// The terminal line follows how Studio was started (command vs desktop icon).
func TestStudioStoppedTextFollowsLaunchMode(t *testing.T) {
	old := executablePathFn
	defer func() { executablePathFn = old }()
	// A path that is absolute on this platform (on Windows "/opt/x/..." is not), and the
	// expected text built with the same quoting the program uses.
	exe := filepath.Join(t.TempDir(), "xyz-memory")
	executablePathFn = func() (string, error) { return exe, nil }
	t.Setenv(launcherEnv, "")
	want := cmdQuote(exe) + " start"
	setTestHome(t)
	base, err := defaultMemoryDir()
	if err != nil {
		t.Fatal(err)
	}
	vault := filepath.Join(base, "vault")
	if zh, en := studioStoppedText(t.TempDir()); strings.Contains(zh+en, want) || !strings.Contains(zh, "同一条命令") || !strings.Contains(en, "same command") {
		t.Fatalf("a bare start opens another vault than this one: %q / %q", zh, en)
	}
	if zh, en := studioStoppedText(vault); !strings.Contains(zh, want) || !strings.Contains(en, want) {
		t.Fatalf("command mode should name the full command: %q / %q", zh, en)
	}
	t.Setenv(launcherEnv, "1")
	if zh, en := studioStoppedText(vault); !strings.Contains(zh, "双击") || !strings.Contains(en, "double-click") || strings.Contains(zh, "xyz-memory start") {
		t.Fatalf("icon mode should say double-click: %q / %q", zh, en)
	}
}
