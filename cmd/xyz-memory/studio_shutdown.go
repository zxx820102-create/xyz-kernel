package main

import (
	"context"
	"net/http"
	"sync"
	"time"
)

// handleStudioShutdown gracefully stops the local loopback Studio server when
// the human owner clicks "安全关闭 / Stop" in the UI. It requires both the
// session token and same-origin JSON headers, responds first, then shuts down.
func handleStudioShutdown(token string, onStop func()) http.HandlerFunc {
	var once sync.Once
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireStudioAuth(w, r, http.MethodPost, token) || !studioSameOriginJSON(w, r) {
			return
		}
		writeStudioJSON(w, map[string]any{"ok": true, "status": "stopping"})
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

func stopStudioServerGracefully(srv *http.Server) {
	time.Sleep(120 * time.Millisecond)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_ = srv.Shutdown(ctx)
}

func ignoreServerClosed(err error) error {
	if err == http.ErrServerClosed {
		return nil
	}
	return err
}
