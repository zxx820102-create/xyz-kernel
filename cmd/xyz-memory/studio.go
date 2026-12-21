package main

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	studioCookieName = "xyz_memory_studio"
	maxStudioImport  = 64 << 20
	maxStudioForget  = 1 << 10
	// 候选措辞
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

func handleStudioRoot(token string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		writeStudioSecurityHeaders(w)
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		if qTok := r.URL.Query().Get("token"); qTok != "" && tokenMatches(qTok, token) {
			http.SetCookie(w, &http.Cookie{
				Name: studioCookieName, Value: token, Path: "/",
				HttpOnly: true, SameSite: http.SameSiteStrictMode,
			})
			http.Redirect(w, r, "/", http.StatusSeeOther)
			return
		}
		if !studioAuthed(r, token) {
			http.Error(w, studioUnauthorizedText(), http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(studioHTML))
	}
}

func requireStudioAuth(w http.ResponseWriter, r *http.Request, method, token string) bool {
	writeStudioSecurityHeaders(w)
	if r.Method != method || !studioAuthed(r, token) {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return false
	}
	return true
}

// A page on another local port shares the Studio cookie (SameSite ignores
// ports). Writes therefore require a same-origin Origin when one is sent and an
// application/json body, which a cross-origin page cannot send without CORS.
func studioSameOriginJSON(w http.ResponseWriter, r *http.Request) bool {
	if origin := r.Header.Get("Origin"); origin != "" && origin != "http://"+r.Host {
		http.Error(w, "forbidden", http.StatusForbidden)
		return false
	}
	media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || media != "application/json" {
		http.Error(w, "bad request", http.StatusBadRequest)
		return false
	}
	return true
}

func writeStudioJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

func handleStudioSearch(mu *sync.Mutex, dir string, key [32]byte, token string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireStudioAuth(w, r, http.MethodGet, token) {
			return
		}
		qv := r.URL.Query()
		ctx, k := defaultContext, 0
		if s := qv.Get("context"); s != "" {
			n, err := strconv.Atoi(s)
			if err != nil || n < 0 {
				http.Error(w, "bad context", http.StatusBadRequest)
				return
			}
			ctx = n
		}
		if s := qv.Get("k"); s != "" {
			n, err := strconv.Atoi(s)
			if err != nil || n < 1 {
				http.Error(w, "bad k", http.StatusBadRequest)
				return
			}
			k = n
		}
		lo, hi, err := parseDateWindow(qv.Get("from"), qv.Get("to"), qv.Get("month"), searchLoc, time.Now())
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		mu.Lock()
		res, err := searchVaultContext(dir, key, searchOpts{Query: qv.Get("q"), Source: qv.Get("source"), Limit: 50, Context: ctx, From: lo, To: hi, Around: qv.Get("around"), K: k})
		mu.Unlock()
		if errors.Is(err, errUnknown) || errors.Is(err, errAmbiguous) {
			http.Error(w, err.Error(), http.StatusNotFound)
			return
		}
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		writeStudioJSON(w, res)
	}
}

// handleStudioImportHelp gives the page the same over-the-limit text the server
// sends with a 413: the page stops a big file itself, before any upload, and
// still owes the person the command with this vault's real key and folder.
func handleStudioImportHelp(dir, token string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireStudioAuth(w, r, http.MethodGet, token) {
			return
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = w.Write([]byte(tooBigMessage(dir)))
	}
}

func handleStudioImport(mu *sync.Mutex, dir string, key [32]byte, token string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireStudioAuth(w, r, http.MethodPost, token) || !studioSameOriginJSON(w, r) {
			return
		}
		var req struct {
			Source   string `json:"source"`
			Filename string `json:"filename"`
			Content  string `json:"content"`
			// A zip is binary: the page sends it as base64, never as text.
			ContentB64 string `json:"content_b64"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxStudioImport)).Decode(&req); err != nil {
			var tooBig *http.MaxBytesError
			if errors.As(err, &tooBig) {
				http.Error(w, tooBigMessage(dir), http.StatusRequestEntityTooLarge)
				return
			}
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		raw := []byte(req.Content)
		if req.ContentB64 != "" {
			var derr error
			if raw, derr = base64.StdEncoding.DecodeString(req.ContentB64); derr != nil {
				http.Error(w, "content_b64 不是有效的 base64，先没有存。 / content_b64 is not valid base64; nothing was saved.", http.StatusBadRequest)
				return
			}
		}
		rows, err := parseDirectInput(req.Source, req.Filename, raw)
		if errors.Is(err, errNotText) {
			http.Error(w, err.Error(), http.StatusUnsupportedMediaType)
			return
		}
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		mu.Lock()
		st, err := ingestRecordsEx(dir, key, rows, maxRecords)
		mu.Unlock()
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		writeStudioJSON(w, map[string]int{"added": st.Added, "skipped_dup": st.Skipped, "enriched": st.Enriched, "volumes_written": st.Written})
	}
}

func handleStudioForget(mu *sync.Mutex, dir string, key [32]byte, token string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		writeStudioSecurityHeaders(w)
		if r.Method != http.MethodPost || !studioAuthed(r, token) {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		if !studioSameOriginJSON(w, r) {
			return
		}
		raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxStudioForget))
		id, opt, confirmed := confirmedForgetID(raw)
		if err != nil || !confirmed {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		mu.Lock()
		n, err := forgetRecord(dir, key, id, opt)
		mu.Unlock()
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]int{"forgotten": n})
	}
}

func handleStudioSelection(mu *sync.Mutex, dir string, key [32]byte, token string, fn func(string, [32]byte, []string) (string, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireStudioAuth(w, r, http.MethodPost, token) {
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
		text, err := fn(dir, key, req.IDs)
		mu.Unlock()
		if err != nil {
			http.Error(w, err.Error(), http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = w.Write([]byte(text))
	}
}

func handleStudioCosmosStatus(dir, token string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireStudioAuth(w, r, http.MethodGet, token) {
			return
		}
		paths := discoverCausalCapsules(dir)
		if len(paths) == 0 {
			writeStudioJSON(w, map[string]any{"attached": false})
			return
		}
		cartridges := make([]map[string]any, 0, len(paths))
		for _, p := range paths {
			vc, err := loadVerifiedCosmosForVault(dir, p)
			if err != nil {
				writeStudioJSON(w, map[string]any{"attached": false, "error": err.Error()})
				return
			}
			cartridges = append(cartridges, cosmosSummaryMap(vc))
		}
		out := map[string]any{"attached": true, "cartridges": cartridges}
		for k, v := range cartridges[0] {
			out[k] = v
		}
		writeStudioJSON(w, out)
	}
}

func handleStudioCosmosPath(dir, token string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireStudioAuth(w, r, http.MethodGet, token) {
			return
		}
		target := strings.TrimSpace(r.URL.Query().Get("target"))
		if target == "" {
			http.Error(w, "target is required", http.StatusBadRequest)
			return
		}
		mode := r.URL.Query().Get("mode")
		if mode == "" {
			mode = "B"
		}
		paths := discoverCausalCapsules(dir)
		if len(paths) == 0 {
			http.Error(w, "no cosmos.xyz capsule attached", http.StatusNotFound)
			return
		}
		cartName, p, err := resolveCosmosPathForVault(dir, paths, strings.TrimSpace(r.URL.Query().Get("capsule")), target, mode)
		if err != nil {
			code := http.StatusNotFound
			if strings.Contains(err.Error(), "cosmos capsule") || strings.Contains(err.Error(), "trusted signer") {
				code = http.StatusBadRequest
			}
			http.Error(w, err.Error(), code)
			return
		}
		w.Header().Set("X-XYZ-Cartridge", cartName)
		writeStudioJSON(w, p)
	}
}

// Match the literal HTTP authority without resolving it or accepting all of 127/8.
func validStudioHost(host string) bool {
	if _, port, err := net.SplitHostPort(host); err == nil {
		if _, err := strconv.ParseUint(port, 10, 16); err != nil {
			return false
		}
		host = strings.TrimSuffix(host, ":"+port) // preserve IPv6 brackets
	}
	return host == "127.0.0.1" || host == "localhost" || host == "[::1]"
}

func newStudioHandler(dir string, key [32]byte, token string) http.Handler {
	var mu sync.Mutex
	mux := http.NewServeMux()
	mux.HandleFunc("/", handleStudioRoot(token))
	mux.HandleFunc("/api/capabilities", handleStudioCapabilities(dir, token))
	mux.HandleFunc("/api/search", handleStudioSearch(&mu, dir, key, token))
	mux.HandleFunc("/api/import", handleStudioImport(&mu, dir, key, token))
	mux.HandleFunc("/api/import-help", handleStudioImportHelp(dir, token))
	mux.HandleFunc("/api/forget", handleStudioForget(&mu, dir, key, token))
	mux.HandleFunc("/api/excerpt", handleStudioSelection(&mu, dir, key, token, buildHandoffExcerpt))
	mux.HandleFunc("/api/wisdom-capsule", handleStudioSelection(&mu, dir, key, token, buildWisdomCapsule))
	mux.HandleFunc("/api/failed-lesson", handleStudioSelection(&mu, dir, key, token, buildFailedLessonCapsule))
	mux.HandleFunc("/api/cosmos/status", handleStudioCosmosStatus(dir, token))
	mux.HandleFunc("/api/cosmos/path", handleStudioCosmosPath(dir, token))
	mux.HandleFunc("/api/cosmos/install", handleStudioCosmosInstall(dir, token))
	mux.HandleFunc("/api/cosmos/pack", handleStudioCosmosPack(dir, token))
	mux.HandleFunc("/api/cosmos/starter", handleStudioStarterCartridge(dir, token))
	mux.HandleFunc("/api/key/split", handleStudioKeySplit(key, token))
	mux.HandleFunc("/api/key/verify-recovery", handleStudioKeyVerifyRecovery(key, token))
	mux.HandleFunc("/api/mcp-config", handleStudioMCPConfig(dir, token, resolvedExecutable(os.Executable)))
	mux.HandleFunc("/api/efficiency", handleStudioEfficiency(dir, key, token))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !validStudioHost(r.Host) {
			writeStudioSecurityHeaders(w)
			http.Error(w, "forbidden host", http.StatusForbidden)
			return
		}
		// Preserve the default server-wide response after checking Host.
		if r.Method == http.MethodOptions && r.RequestURI == "*" {
			w.Header().Set("Content-Length", "0")
			return
		}
		mux.ServeHTTP(w, r)
	})
}

func studioAuthed(r *http.Request, token string) bool {
	if c, err := r.Cookie(studioCookieName); err == nil && tokenMatches(c.Value, token) {
		return true
	}
	return tokenMatches(r.Header.Get("X-XYZ-Memory-Token"), token)
}

func listenStudio(dir string, key [32]byte, listen string, out io.Writer, autoOpen bool) (*http.Server, net.Listener, error) {
	return listenStudioAt(dir, key, listen, false, out, autoOpen)
}

// listenStudioAt: fixedPort means the person chose the port with --port, so it is never
// swapped for another one, and the session is remembered so a later start finds it.
func listenStudioAt(dir string, key [32]byte, listen string, fixedPort bool, out io.Writer, autoOpen bool) (*http.Server, net.Listener, error) {
	defaultPort := listen == ""
	if defaultPort {
		listen = defaultStudioAddr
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
	if err != nil && defaultPort {
		if ln, err = net.Listen("tcp", "127.0.0.1:0"); err == nil {
			notePortBusy(out, ln.Addr().String())
		}
	}
	if err != nil && fixedPort {
		return nil, nil, portBusyError(listen, err)
	}
	if err != nil {
		return nil, nil, err
	}
	url := fmt.Sprintf("http://%s/?token=%s", ln.Addr().String(), tok)
	if defaultPort || fixedPort {
		writeStudioSession(dir, url, tok)
	}
	announceStudio(out, url, "XYZ 主权记忆室已就绪（仅本机）：%s\n", launcherReady, autoOpen)
	srv := &http.Server{
		Handler:                      newStudioHandler(dir, key, tok),
		ReadHeaderTimeout:            10 * time.Second,
		DisableGeneralOptionsHandler: true, // route OPTIONS * through the Host check
	}
	return srv, ln, nil
}

// announceStudio keeps the token URL off the screen in launch mode (RED P1-4).
// In launch mode it opens first, then prints exactly one line that matches the result.
func announceStudio(out io.Writer, url, cliLine, launchLine string, autoOpen bool) {
	if !launchMode() {
		fmt.Fprintf(out, cliLine, url)
		if autoOpen {
			_ = openBrowserFn(url)
		}
		return
	}
	if autoOpen && openBrowserFn(url) == nil {
		fmt.Fprintln(out, launchLine)
	} else {
		fmt.Fprintln(out, launcherOpenFailed)
	}
}

func serveStudio(dir string, key [32]byte, listen string, out io.Writer, autoOpen bool) error {
	srv, ln, err := listenStudio(dir, key, listen, out, autoOpen)
	if err != nil {
		return err
	}
	return srv.Serve(ln)
}

// serveStudioAt is serveStudio for a port the person chose with --port.
func serveStudioAt(dir string, key [32]byte, listen string, fixedPort bool, out io.Writer, autoOpen bool) error {
	if !fixedPort {
		return serveStudio(dir, key, listen, out, autoOpen)
	}
	srv, ln, err := listenStudioAt(dir, key, listen, true, out, autoOpen)
	if err != nil {
		return err
	}
	return srv.Serve(ln)
}
