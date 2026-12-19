package main

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

const (
	studioCookieName = "xyz_memory_studio"
	maxStudioImport  = 8 << 20
)

func isLoopbackAddr(addr string) bool {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return false
	}
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(strings.Trim(host, "[]"))
	return ip != nil && ip.IsLoopback()
}

func tokenMatches(got, want string) bool {
	return len(got) == len(want) && subtle.ConstantTimeCompare([]byte(got), []byte(want)) == 1
}

func writeStudioSecurityHeaders(w http.ResponseWriter) {
	h := w.Header()
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("X-Frame-Options", "DENY")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Cache-Control", "no-store")
	h.Set("Content-Security-Policy", "default-src 'self'; script-src 'unsafe-inline'; style-src 'unsafe-inline'; connect-src 'self'; frame-ancestors 'none'")
}

func newStudioHandler(dir string, key [32]byte, token string) http.Handler {
	var mu sync.Mutex
	mux := http.NewServeMux()

	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		writeStudioSecurityHeaders(w)
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		if qTok := r.URL.Query().Get("token"); qTok != "" && tokenMatches(qTok, token) {
			http.SetCookie(w, &http.Cookie{
				Name:     studioCookieName,
				Value:    token,
				Path:     "/",
				HttpOnly: true,
				SameSite: http.SameSiteStrictMode,
			})
			http.Redirect(w, r, "/", http.StatusSeeOther)
			return
		}
		if !studioAuthed(r, token) {
			http.Error(w, "请使用终端打印的带口令链接打开主权记忆室", http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(studioHTML))
	})

	mux.HandleFunc("/api/search", func(w http.ResponseWriter, r *http.Request) {
		writeStudioSecurityHeaders(w)
		if r.Method != http.MethodGet || !studioAuthed(r, token) {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		mu.Lock()
		res, err := searchVaultDir(dir, key, r.URL.Query().Get("q"), r.URL.Query().Get("source"), 50)
		mu.Unlock()
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(res)
	})

	mux.HandleFunc("/api/import", func(w http.ResponseWriter, r *http.Request) {
		writeStudioSecurityHeaders(w)
		if r.Method != http.MethodPost || !studioAuthed(r, token) {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		var req struct {
			Source   string `json:"source"`
			Filename string `json:"filename"`
			Content  string `json:"content"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxStudioImport)).Decode(&req); err != nil {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		rows, err := parseDirectInput(req.Source, req.Filename, []byte(req.Content))
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		mu.Lock()
		added, skipped, written, err := ingestRecordsToDir(dir, key, rows, maxRecords)
		mu.Unlock()
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]int{
			"added": added, "skipped_dup": skipped, "volumes_written": written,
		})
	})

	mux.HandleFunc("/api/excerpt", func(w http.ResponseWriter, r *http.Request) {
		writeStudioSecurityHeaders(w)
		if r.Method != http.MethodPost || !studioAuthed(r, token) {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		var req struct {
			IDs []string `json:"ids"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 256<<10)).Decode(&req); err != nil || len(req.IDs) == 0 {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		mu.Lock()
		md, err := buildHandoffExcerpt(dir, key, req.IDs)
		mu.Unlock()
		if err != nil {
			http.Error(w, err.Error(), http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = w.Write([]byte(md))
	})

	mux.HandleFunc("/api/wisdom-capsule", func(w http.ResponseWriter, r *http.Request) {
		writeStudioSecurityHeaders(w)
		if r.Method != http.MethodPost || !studioAuthed(r, token) {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		var req struct {
			IDs []string `json:"ids"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 256<<10)).Decode(&req); err != nil || len(req.IDs) == 0 {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		mu.Lock()
		capMD, err := buildWisdomCapsule(dir, key, req.IDs)
		mu.Unlock()
		if err != nil {
			http.Error(w, err.Error(), http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = w.Write([]byte(capMD))
	})

	return mux
}

func studioAuthed(r *http.Request, token string) bool {
	if c, err := r.Cookie(studioCookieName); err == nil && tokenMatches(c.Value, token) {
		return true
	}
	return tokenMatches(r.Header.Get("X-XYZ-Memory-Token"), token)
}

func listenStudio(dir string, key [32]byte, listen string, out io.Writer) (*http.Server, net.Listener, error) {
	if listen == "" {
		listen = "127.0.0.1:8798"
	}
	if !isLoopbackAddr(listen) {
		return nil, nil, errLoopback
	}
	var raw [24]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return nil, nil, err
	}
	tok := hex.EncodeToString(raw[:])
	ln, err := net.Listen("tcp", listen)
	if err != nil {
		return nil, nil, err
	}
	fmt.Fprintf(out, "XYZ 主权记忆室已就绪（仅本机）：http://%s/?token=%s\n", ln.Addr().String(), tok)
	srv := &http.Server{
		Handler:           newStudioHandler(dir, key, tok),
		ReadHeaderTimeout: 10 * time.Second,
	}
	return srv, ln, nil
}

func serveStudio(dir string, key [32]byte, listen string, out io.Writer) error {
	srv, ln, err := listenStudio(dir, key, listen, out)
	if err != nil {
		return err
	}
	return srv.Serve(ln)
}
