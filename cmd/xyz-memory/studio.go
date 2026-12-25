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
	"path/filepath"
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
		_, _ = w.Write([]byte(strings.Replace(studioHTML, "</body>", studioTrustWelcomeHTML+"</body>", 1)))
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

// studioSameOrigin is the Origin half of the gate, for every POST route.
// A browser always sends Origin on a cross-site POST ("null" included), so a
// foreign or null Origin is refused; no Origin means a non-browser client
// (curl, the MCP bridge), which still needs the token.
func studioSameOrigin(w http.ResponseWriter, r *http.Request) bool {
	if origin := r.Header.Get("Origin"); origin != "" && origin != "http://"+r.Host {
		http.Error(w, "forbidden", http.StatusForbidden)
		return false
	}
	return true
}

// A page on another local port shares the Studio cookie (SameSite ignores
// ports). Writes therefore require a same-origin Origin when one is sent and an
// application/json body, which a cross-origin page cannot send without CORS.
func studioSameOriginJSON(w http.ResponseWriter, r *http.Request) bool {
	if !studioSameOrigin(w, r) {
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
		res, err := searchVaultContext(dir, key, searchOpts{Query: qv.Get("q"), Source: qv.Get("source"), Limit: 50, ForPage: true, Context: ctx, From: lo, To: hi, Around: qv.Get("around"), K: k})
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
			// ByHand is sent only by the note box: the owner typing, not a dropped file.
			ByHand bool `json:"by_hand"`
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
		seats := seatIndex{}
		rows, err := parseImportRows(req.ByHand, req.Source, req.Filename, raw, seats)
		if errors.Is(err, errNotText) {
			http.Error(w, err.Error(), http.StatusUnsupportedMediaType)
			return
		}
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		mu.Lock()
		res, err := ingestRecords(dir, key, rows, maxRecords, req.ByHand, seats)
		mu.Unlock()
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		out := map[string]any{"added": res.Added, "skipped_dup": res.Skipped - res.Blocked, "enriched": res.Enriched, "volumes_written": res.Written, "kind": recognisedKind(rows), "found": len(rows)}
		if n := len(res.Resaved); n > 0 {
			out["resaved"] = n
		}
		if res.Blocked > 0 {
			out["blocked_forgotten"] = res.Blocked
		}
		if res.Unsure > 0 {
			out["unsure_forgotten"] = res.Unsure
		}
		writeStudioJSON(w, out)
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
		was := replacedBy(dir, key, id)
		same := sameMessage(dir, key, id)
		n, err := forgetRecord(dir, key, id, opt)
		if err == nil {
			_ = forgetAsked(dir, key, id) // the sealed file holds an ID and days only; the next answer clears it too
		}
		mu.Unlock()
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		out := map[string]any{"forgotten": n}
		if retold := retoldAfterForget(dir, key, same...); n > 0 && len(retold) > 0 {
			out["retold"] = retold
		}
		if again := countsAgain(dir, key, was); n > 0 && len(again) > 0 {
			out["again"] = again
		}
		writeStudioJSON(w, out)
	}
}

func handleStudioSelection(mu *sync.Mutex, dir string, key [32]byte, token string, fn func(string, [32]byte, []string) (string, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireStudioAuth(w, r, http.MethodPost, token) || !studioSameOrigin(w, r) {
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

func validStudioHost(host string) bool {
	if _, port, err := net.SplitHostPort(host); err == nil {
		if _, err := strconv.ParseUint(port, 10, 16); err != nil {
			return false
		}
		host = strings.TrimSuffix(host, ":"+port) // preserve IPv6 brackets
	}
	return host == "127.0.0.1" || host == "localhost" || host == "[::1]"
}

func newStudioHandler(dir string, key [32]byte, token string, onStop ...func()) http.Handler {
	var stopFn func()
	if len(onStop) > 0 {
		stopFn = onStop[0]
	}
	var mu sync.Mutex
	mux := http.NewServeMux()
	mux.HandleFunc("/", handleStudioRoot(token))
	mux.HandleFunc("/api/capabilities", handleStudioCapabilities(dir, token))
	mux.HandleFunc("/api/search", handleStudioSearch(&mu, dir, key, token))
	mux.HandleFunc("/api/import", handleStudioImport(&mu, dir, key, token))
	mux.HandleFunc("/api/import-help", handleStudioImportHelp(dir, token))
	mux.HandleFunc("/api/proposals", handleStudioProposals(&mu, dir, key, token))
	mux.HandleFunc("/api/daily", handleStudioDaily(&mu, dir, key, token))
	mux.HandleFunc("/api/ai-access", handleStudioAIAccess(dir, token))
	mux.HandleFunc("/api/forget", handleStudioForget(&mu, dir, key, token))
	mux.HandleFunc("/api/excerpt", handleStudioSelection(&mu, dir, key, token, buildHandoffExcerpt))
	mux.HandleFunc("/api/wisdom-capsule", handleStudioSelection(&mu, dir, key, token, buildWisdomCapsule))
	mux.HandleFunc("/api/failed-lesson", handleStudioSelection(&mu, dir, key, token, buildFailedLessonCapsule))
	mux.HandleFunc("/api/experience-card", handleStudioSelection(&mu, dir, key, token, buildExperienceCartridgeTSV))
	mux.HandleFunc("/api/cosmos/status", handleStudioCosmosStatus(dir, token))
	mux.HandleFunc("/api/cosmos/path", handleStudioCosmosPath(dir, token))
	mux.HandleFunc("/api/cosmos/install", handleStudioCosmosInstall(dir, token))
	mux.HandleFunc("/api/cosmos/pack", handleStudioCosmosPack(dir, token))
	mux.HandleFunc("/api/cosmos/starter", handleStudioStarterCartridge(dir, token))
	mux.HandleFunc("/api/backup", handleStudioBackup(dir, key, token))
	mux.HandleFunc("/api/restore", handleStudioRestore(&mu, dir, key, token))
	mux.HandleFunc("/api/key/split", handleStudioKeySplit(key, token))
	mux.HandleFunc("/api/key/verify-recovery", handleStudioKeyVerifyRecovery(dir, key, token))
	mux.HandleFunc("/api/mcp-config", handleStudioMCPConfig(dir, token, resolvedExecutable(executablePathFn)))
	mux.HandleFunc("/api/efficiency", handleStudioEfficiency(dir, key, token))
	mux.HandleFunc("/api/trust", handleStudioTrust(&mu, dir, key, token))
	mux.HandleFunc("/api/desktop-icon", handleStudioIcon(dir, token))
	mux.HandleFunc("/api/shutdown", handleStudioShutdown(dir, token, stopFn))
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
	if err != nil && defaultPort && reuseJustStarted(dir, out, autoOpen) {
		return nil, nil, errReused
	}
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
	if !announceStudio(out, url, "XYZ 主权记忆室已就绪（仅本机）：%s\n", launcherReady, autoOpen) && openedByAI() {
		_ = ln.Close() // nobody would see this room; the AI is told, and can say so
		_ = os.Remove(filepath.Join(dir, studioSessionFile))
		return nil, nil, errNoBrowser
	}
	srv := &http.Server{
		ReadHeaderTimeout:            10 * time.Second,
		DisableGeneralOptionsHandler: true, // route OPTIONS * through the Host check
	}
	drained := make(chan struct{})
	studioDrains.Store(srv, drained)
	srv.Handler = newStudioHandler(dir, key, tok, func() { stopStudioServerGracefully(srv, drained) })
	return srv, ln, nil
}

func serveStudio(dir string, key [32]byte, listen string, out io.Writer, autoOpen bool) error {
	srv, ln, err := listenStudio(dir, key, listen, out, autoOpen)
	if errors.Is(err, errReused) {
		return nil
	}
	if err != nil {
		return err
	}
	return serveUntilDrained(srv, ln, dir, out)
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
	return serveUntilDrained(srv, ln, dir, out)
}
