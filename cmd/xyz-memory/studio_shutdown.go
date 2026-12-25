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
		return "已安全关闭，已经在写的东西都写完了。\n下次回来：再双击一次刚才打开它的那个图标。",
			"Stopped safely; anything already being written was finished first.\nTo come back: double-click the icon you opened it with again."
	}
	c := cmdRef()
	return "已安全关闭，已经在写的东西都写完了。\n下次回来：打开终端，粘贴下面这一行，按回车（每次启动都会换新链接，今天的链接以后打不开）：\n" + c + " start",
		"Stopped safely; anything already being written was finished first.\nTo come back: open a terminal, paste the line below and press Enter (each start makes a new link; today's link will not open again):\n" + c + " start"
}

// handleStudioShutdown gracefully stops the local loopback Studio server when
// the human owner clicks "安全关闭 / Stop" in the UI. It requires both the
// session token and same-origin JSON headers, responds first, then shuts down.
func handleStudioShutdown(dir, token string, onStop func()) http.HandlerFunc {
	var once sync.Once
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireStudioAuth(w, r, http.MethodPost, token) || !studioSameOriginJSON(w, r) {
			return
		}
		zh, en := studioStoppedText()
		if _, _, state := planIcon(dir); state == iconReady {
			zh, en = iconReturnText()
		}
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
