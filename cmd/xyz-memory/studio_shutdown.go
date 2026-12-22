package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"sync"
	"time"
)

// studioStopGrace is how long a stop waits for requests already running (an import
// being written) before it gives up. It is long on purpose: a big import takes seconds,
// and cutting it off loses data. A var so a test can shorten it.
var studioStopGrace = 2 * time.Minute

// studioDrains maps each server to a channel that is closed once Shutdown has finished
// waiting for the requests that were already running. Serve returns as soon as Shutdown
// starts, so serveUntilDrained waits on this channel before the program is allowed to exit.
var studioDrains sync.Map // *http.Server -> chan struct{}

// studioStoppedText says how to open Studio again; the server knows which way it was started.
func studioStoppedText() (zh, en string) {
	if launchMode() {
		return "已安全关闭，已经在写的东西都写完了。下次要用，再双击一次桌面图标。",
			"Stopped safely; anything already being written was finished first. Next time, double-click the desktop icon again."
	}
	c := cmdRef()
	return "已安全关闭，已经在写的东西都写完了。下次要用，再运行 " + c + " start（链接每次启动都会换新）。",
		"Stopped safely; anything already being written was finished first. Next time, run " + c + " start again (each start prints a new link)."
}

// handleStudioShutdown gracefully stops the local loopback Studio server when
// the human owner clicks "安全关闭 / Stop" in the UI. It requires both the
// session token and same-origin JSON headers, responds first, then shuts down.
func handleStudioShutdown(token string, onStop func()) http.HandlerFunc {
	var once sync.Once
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireStudioAuth(w, r, http.MethodPost, token) || !studioSameOriginJSON(w, r) {
			return
		}
		zh, en := studioStoppedText()
		writeStudioJSON(w, map[string]any{"ok": true, "status": "stopping", "message_zh": zh, "message_en": en})
		if flusher, ok := w.(http.Flusher); ok {
			flusher.Flush()
		}
		if onStop != nil {
			once.Do(func() {
				go onStop()
			})
		}
	}
}

// stopStudioServerGracefully lets running requests finish, then closes drained.
func stopStudioServerGracefully(srv *http.Server, drained chan struct{}) {
	time.Sleep(120 * time.Millisecond)
	ctx, cancel := context.WithTimeout(context.Background(), studioStopGrace)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil {
		_ = srv.Close() // gave up waiting: the program is about to exit anyway
	}
	close(drained)
}

// serveUntilDrained is srv.Serve for Studio. When the page's stop button ended it,
// it waits until the requests already running have finished, tells the terminal how
// to start again, and returns nil. Any other end is returned as it is.
func serveUntilDrained(srv *http.Server, ln net.Listener, out io.Writer) error {
	err := srv.Serve(ln)
	if !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	v, ok := studioDrains.Load(srv)
	if !ok {
		return nil
	}
	<-v.(chan struct{})
	studioDrains.Delete(srv)
	zh, en := studioStoppedText()
	fmt.Fprintln(out, zh)
	fmt.Fprintln(out, en)
	return nil
}
