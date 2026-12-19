package main

import (
	"bytes"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStudioSingleInstanceReuseAndStaleCleanup(t *testing.T) {
	dir := t.TempDir()
	var key [32]byte
	key[0] = 9
	tok := "single-instance-tok"
	srv := httptest.NewServer(newStudioHandler(dir, key, tok))
	defer srv.Close()

	var out bytes.Buffer
	// No session file yet.
	if tryReuseRunningStudio(dir, &out, false) {
		t.Fatalf("expected false when no session exists")
	}

	// Corrupted JSON and non-loopback host must be rejected and cleaned up.
	sessPath := filepath.Join(dir, studioSessionFile)
	_ = writePrivateBytes(sessPath, []byte("{bad"))
	if tryReuseRunningStudio(dir, &out, false) {
		t.Fatalf("corrupt session must not be reused")
	}
	writeStudioSession(dir, "http://example.invalid:8798/?token=x", "x")
	if tryReuseRunningStudio(dir, &out, false) {
		t.Fatalf("non-loopback session must not be reused")
	}

	// Wrong token against live server returns 401 and cleans up stale session.
	writeStudioSession(dir, srv.URL+"/?token=wrong", "wrong")
	if tryReuseRunningStudio(dir, &out, false) {
		t.Fatalf("wrong token session must not be reused")
	}

	// Live valid session is reused and opens existing URL.
	liveURL := srv.URL + "/?token=" + tok
	writeStudioSession(dir, liveURL, tok)
	var opened string
	origOpen := openBrowserFn
	openBrowserFn = func(u string) error { opened = u; return nil }
	defer func() { openBrowserFn = origOpen }()

	if !tryReuseRunningStudio(dir, &out, true) {
		t.Fatalf("expected live Studio instance to be reused")
	}
	if opened != liveURL || !strings.Contains(out.String(), liveURL) {
		t.Fatalf("unexpected reuse output=%q opened=%q", out.String(), opened)
	}

	// Shut down server and verify stale session file is cleaned up automatically.
	srv.Close()
	out.Reset()
	if tryReuseRunningStudio(dir, &out, false) {
		t.Fatalf("dead Studio instance must not be reused")
	}
	if _, err := os.Stat(sessPath); !os.IsNotExist(err) {
		t.Fatalf("expected stale session file to be removed, stat err=%v", err)
	}

	// Verify shouldAutoOpen honors XYZ_MEMORY_AUTO_OPEN for macOS .app bundle launches.
	t.Setenv("XYZ_MEMORY_NO_OPEN", "")
	t.Setenv("XYZ_MEMORY_AUTO_OPEN", "1")
	if !shouldAutoOpen(false, false) {
		t.Fatalf("expected auto-open when XYZ_MEMORY_AUTO_OPEN=1")
	}
	t.Setenv("XYZ_MEMORY_AUTO_OPEN", "")
	if !shouldAutoOpen(true, false) || shouldAutoOpen(true, true) {
		t.Fatalf("unexpected shouldAutoOpen default/noOpen behavior")
	}
}
