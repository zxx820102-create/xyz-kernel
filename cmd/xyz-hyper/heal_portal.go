package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"syscall"

	core "github.com/zxx820102-create/xyz-kernel/kernel"
)

// HealingPortalServer wires Module #7 (Reality: 137.508° golden-angle light lattice + 16.18s breath +
// optional 432Hz WebAudio shimmer) directly into Module #6 (DistributedWishSea) + Control-Theory PID
// Homeostasis + Module #1 (16-shard UnifiedUltimateStore) — pure minimalist sanctuary, 0 clutter.
type HealingPortalServer struct {
	mu     sync.Mutex
	sea    *core.DistributedWishSea
	pid    *core.HomeostasisPID
	wishes []core.CommonsWish
	dir    string
	down   sync.Once
	downEr error
}

// healOwnerID is the wisher id every wish posted through this portal carries. The portal is a single-owner,
// loopback+token door, so "the wish-maker" is whoever holds the token: /api/confirm and /api/withdraw always
// act as this id and never take a caller id from the request (a wish somebody else made stays theirs).
const healOwnerID = "visitor"

func NewHealingPortalServer(dataDir string) (*HealingPortalServer, error) {
	key, err := localHealingKey(dataDir)
	if err != nil {
		return nil, err
	}
	sea, err := core.OpenDistributedWishSea(dataDir, &key)
	if err != nil {
		return nil, err
	}
	pid := core.NewHomeostasisPID(100.0, 8, 16)
	return &HealingPortalServer{sea: sea, pid: pid, dir: dataDir}, nil
}

// Shutdown seals the store for the next cold start (Checkpoint: compaction + Hebbian sleep pruning),
// then closes it. Safe to call more than once; waits for any in-flight portal write.
func (s *HealingPortalServer) Shutdown() error {
	s.down.Do(func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		cpErr := s.sea.Checkpoint()
		s.downEr = errors.Join(cpErr, s.sea.Close())
	})
	return s.downEr
}

// decodeHealJSON reads one small JSON body and rejects unknown fields (so a request cannot smuggle in a
// "caller_id" and be mistaken for somebody else).
func decodeHealJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		http.Error(w, "bad json", http.StatusBadRequest)
		return false
	}
	return true
}

func writeHealJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(v)
}

// publicWishOf returns the wish only if it is public; a private one is reported exactly like a missing one.
func (s *HealingPortalServer) publicWishOf(id string) (core.CommonsWish, bool) {
	w, ok := s.sea.LookupWish(id)
	if !ok || !w.Public {
		return core.CommonsWish{}, false
	}
	return w, true
}

func (s *HealingPortalServer) handleConfirm(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ID       string `json:"id"`
		HelperID string `json:"helper_id"`
	}
	if !decodeHealJSON(w, r, &req) {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.publicWishOf(req.ID); !ok {
		http.Error(w, "wish not found", http.StatusNotFound)
		return
	}
	cw, err := s.sea.ConfirmFulfilledDurable(req.ID, healOwnerID, strings.TrimSpace(req.HelperID))
	switch {
	case err == nil:
	case strings.Contains(err.Error(), "ERR_ONLY_WISHER_CAN_CONFIRM_FULFILLMENT"):
		http.Error(w, "只有愿主本人能确认", http.StatusForbidden)
		return
	case strings.Contains(err.Error(), "ERR_INVALID_HELPER"):
		http.Error(w, "helper_id 不能为空，也不能是愿主自己", http.StatusBadRequest)
		return
	default:
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	for i := range s.wishes {
		if s.wishes[i].ID == cw.ID {
			s.wishes[i] = cw
		}
	}
	writeHealJSON(w, map[string]any{
		"ok": true, "id": cw.ID, "fulfilled": cw.Fulfilled, "helper_id": cw.HelperID,
		"public_root": s.sea.PublicRootHex(),
	})
}

// handleRead returns one public wish read back from the store; private, forgotten and unknown ids all give 404.
func (s *HealingPortalServer) handleRead(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	cw, ok := s.sea.ReadPublicWish(r.URL.Query().Get("id"))
	if !ok {
		http.Error(w, "wish not found", http.StatusNotFound)
		return
	}
	writeHealJSON(w, map[string]any{"wish": cw})
}

func (s *HealingPortalServer) handleOffer(w http.ResponseWriter, r *http.Request) {
	var req struct {
		HelperID string `json:"helper_id"`
		Tag      string `json:"tag"`
		Capacity int    `json:"capacity"`
	}
	if !decodeHealJSON(w, r, &req) {
		return
	}
	if len(req.HelperID) > 64 || len(req.Tag) > 64 || req.Capacity > 1_000_000 {
		http.Error(w, "too long", http.StatusBadRequest)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	o, err := s.sea.RegisterOffer(strings.TrimSpace(req.HelperID), req.Tag, req.Capacity)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	writeHealJSON(w, map[string]any{"ok": true, "offer": o})
}

func (s *HealingPortalServer) handleMatch(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	offers, err := s.sea.MatchHelpers(r.URL.Query().Get("id"))
	if err != nil {
		http.Error(w, "wish not found", http.StatusNotFound)
		return
	}
	writeHealJSON(w, map[string]any{"id": r.URL.Query().Get("id"), "helpers": offers})
}

func (s *HealingPortalServer) handleWithdraw(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ID string `json:"id"`
	}
	if !decodeHealJSON(w, r, &req) {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	err := s.sea.WithdrawWishDurable(req.ID, healOwnerID)
	switch {
	case err == nil:
	case strings.Contains(err.Error(), "ERR_WISH_NOT_FOUND"):
		http.Error(w, "wish not found", http.StatusNotFound)
		return
	case strings.Contains(err.Error(), "ERR_ONLY_WISHER_CAN_WITHDRAW"):
		http.Error(w, "只有愿主本人能撤回", http.StatusForbidden)
		return
	default:
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	kept := s.wishes[:0]
	for _, cw := range s.wishes {
		if cw.ID != req.ID {
			kept = append(kept, cw)
		}
	}
	s.wishes = kept
	writeHealJSON(w, map[string]any{"ok": true, "id": req.ID, "public_root": s.sea.PublicRootHex()})
}

// handleExport seals the PUBLIC wish sea (private wishes never enter it) into a .xyz capsule and sends it.
func (s *HealingPortalServer) handleExport(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	outDir := filepath.Join(s.dir, "exports")
	if err := core.MkdirPrivate(outDir); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	out := filepath.Join(outDir, "public-sea.xyz")
	if _, err := s.sea.ExportPublicSeaToXYZ(out, "heal-portal"); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	raw, err := os.ReadFile(out)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", `attachment; filename="public-sea.xyz"`)
	_, _ = w.Write(raw)
}

func (s *HealingPortalServer) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		// 门户只有四条路由。别的 /api/* 回 404，不能落到首页 HTML 上假装成功。
		if strings.HasPrefix(r.URL.Path, "/api/") {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(healingPortalHTML))
	})
	mux.HandleFunc("/api/wishes", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		s.mu.Lock()
		defer s.mu.Unlock()
		// 公开愿以愿之海为准（启动时已从日志回放、按 ID 去重），不在内存里另存一份
		wishes := s.sea.PublicWishes()
		_ = json.NewEncoder(w).Encode(map[string]any{
			"public_root":  s.sea.PublicRootHex(),
			"shield_bits":  s.pid.CurrentBits(),
			"public_count": len(wishes),
			"wishes":       wishes,
		})
	})
	mux.HandleFunc("/api/wall-pulse", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_ = json.NewEncoder(w).Encode(map[string]string{"line": wallPulseLine()})
	})
	mux.HandleFunc("/api/wish", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Text   string `json:"text"`
			Public bool   `json:"public"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req); err != nil {
			http.Error(w, "bad json", http.StatusBadRequest)
			return
		}
		text := strings.TrimSpace(req.Text)
		if text == "" {
			http.Error(w, "empty wish", http.StatusBadRequest)
			return
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		bits, _ := s.pid.ObserveLoad(float64(len(s.sea.PublicWishes()) + 1))
		stamp := core.MintZeroMoneyStamp("visitor|healing/wish|"+text, bits)
		cw, err := s.sea.PostWishGuarded("visitor", "healing/wish", text, req.Public, stamp, s.pid)
		if err != nil {
			if persistFailed(err) {
				http.Error(w, "没能确认心愿已保存，请稍后再试。", http.StatusInternalServerError)
				return
			}
			http.Error(w, err.Error(), http.StatusTooManyRequests)
			return
		}

		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"ok":          true,
			"id":          cw.ID,
			"public":      req.Public,
			"public_root": s.sea.PublicRootHex(),
			"shield_bits": s.pid.CurrentBits(),
		})
	})
	mux.HandleFunc("/api/confirm", s.handleConfirm)
	mux.HandleFunc("/api/offer", s.handleOffer)
	mux.HandleFunc("/api/read", s.handleRead)
	mux.HandleFunc("/api/match", s.handleMatch)
	mux.HandleFunc("/api/withdraw", s.handleWithdraw)
	mux.HandleFunc("/api/export.xyz", s.handleExport)
	return onlyMethods(mux, map[string]string{
		"/api/wish":       http.MethodPost,
		"/api/confirm":    http.MethodPost,
		"/api/offer":      http.MethodPost,
		"/api/withdraw":   http.MethodPost,
		"/api/match":      http.MethodGet,
		"/api/read":       http.MethodGet,
		"/api/export.xyz": http.MethodGet,
	})
}

func healDataDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil || !filepath.IsAbs(home) {
		return "", fmt.Errorf("需要当前用户的主目录")
	}
	return filepath.Join(home, ".xyz", "heal"), nil
}

func runHealingPortal(listenAddr string, lan bool) {
	if _, err := resolveBindAuth(listenAddr, lan, os.Getenv); err != nil {
		fmt.Fprintf(os.Stderr, "heal: %v\n", err)
		os.Exit(2)
	}
	dir, err := healDataDir()
	if err != nil {
		fmt.Fprintf(os.Stderr, "heal: %v\n", err)
		os.Exit(1)
	}
	srv, err := NewHealingPortalServer(dir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "heal 启动失败：%v\n", err)
		os.Exit(1)
	}
	// 门户靠 Ctrl-C / 终止信号收摊：先 Checkpoint 再关库（serveGuarded 只会 os.Exit，不跑 defer）。
	sigc := make(chan os.Signal, 1)
	signal.Notify(sigc, os.Interrupt, syscall.SIGTERM)
	go func() {
		<-sigc
		if err := srv.Shutdown(); err != nil {
			fmt.Fprintf(os.Stderr, "heal 收摊出错：%v\n", err)
			os.Exit(1)
		}
		os.Exit(0)
	}()
	fmt.Printf("XYZ HEALING SANCTUARY (137.508° + 16.18s + PID WishSea) -> http://%s\n", listenAddr)
	serveGuarded("heal", listenAddr, lan, dir, srv.Handler())
}

// cmdHeal is the `heal` entry: `heal [addr] [--lan]` starts the portal; `heal --read-private <id>` is the
// offline check step from docs/HEALING-WEAVE.md (reads this machine's store, plaintext only to the terminal).
func cmdHeal(a []string) {
	if code, handled := healOffline(a, os.Stdout, os.Stderr, stdoutIsTerminal()); handled {
		os.Exit(code)
	}
	a, lan := takeLanFlag(a)
	runHealingPortal(argOr(a, 2, "127.0.0.1:8799"), lan)
}

// healOffline runs an offline sub-action if `a` asks for one. handled=false means "not an offline call".
func healOffline(a []string, stdout, stderr io.Writer, tty bool) (code int, handled bool) {
	for i, arg := range a {
		if arg != "--read-private" {
			continue
		}
		if i+1 >= len(a) {
			fmt.Fprintln(stderr, "heal --read-private 需要一个愿的 id")
			return 2, true
		}
		dir, err := healDataDir()
		if err != nil {
			fmt.Fprintf(stderr, "heal: %v\n", err)
			return 1, true
		}
		return readPrivateWish(dir, a[i+1], stdout, stderr, tty), true
	}
	return 0, false
}

var healWishIDRe = regexp.MustCompile(`^[0-9a-f]{20}$`)

func stdoutIsTerminal() bool {
	st, err := os.Stdout.Stat()
	return err == nil && st.Mode()&os.ModeCharDevice != 0
}

// readPrivateWish opens the local store read-only in spirit (it never creates a key or a directory),
// decrypts one private wish and prints it. Plaintext goes only to memory and to a terminal: if stdout is
// not a terminal (a pipe or a file) it refuses before opening anything.
func readPrivateWish(dir, id string, stdout, stderr io.Writer, tty bool) int {
	id = strings.TrimPrefix(strings.TrimSpace(id), "priv_wish/")
	if !healWishIDRe.MatchString(id) {
		fmt.Fprintln(stderr, "heal: 愿的 id 应是 20 位小写十六进制（也可写成 priv_wish/<id>）")
		return 2
	}
	if !tty {
		fmt.Fprintln(stderr, "heal: 拒绝：私愿明文只给终端看，标准输出不是终端（别重定向或接管道）")
		return 2
	}
	keyPath := filepath.Join(dir, "healing.key")
	if _, err := os.Lstat(keyPath); err != nil {
		fmt.Fprintf(stderr, "heal: 本机没有 %s，没有可核对的私愿库\n", keyPath)
		return 1
	}
	if st, err := os.Stat(filepath.Join(dir, "store")); err != nil || !st.IsDir() {
		fmt.Fprintf(stderr, "heal: 本机没有私愿库 %s\n", filepath.Join(dir, "store"))
		return 1
	}
	key, err := readHealingKey(keyPath)
	if err != nil {
		fmt.Fprintf(stderr, "heal: %v\n", err)
		return 1
	}
	sea, err := core.OpenDistributedWishSea(dir, &key)
	if err != nil {
		fmt.Fprintf(stderr, "heal: 打开私愿库失败：%v\n", err)
		return 1
	}
	defer sea.Close()
	plain, err := sea.ReadPrivateWish(id)
	if err != nil {
		fmt.Fprintf(stderr, "heal: 读不出这条私愿：%v\n", err)
		return 1
	}
	var cw core.CommonsWish
	if json.Unmarshal(plain, &cw) != nil {
		fmt.Fprintf(stderr, "heal: 私愿内容格式不对\n")
		return 1
	}
	fmt.Fprintf(stdout, "愿 %s（私愿，只在本机）\n标签：%s\n愿主：%s\n内容：%s\n", cw.ID, healPlain(cw.Tag), healPlain(cw.WisherID), healPlain(cw.Description))
	return 0
}

// healPlain strips terminal control characters so a stored text cannot drive the terminal.
func healPlain(s string) string {
	return strings.Map(func(r rune) rune {
		if r == '\n' || r == '\t' || (r >= 0x20 && r != 0x7f && !(r >= 0x80 && r <= 0x9f)) {
			return r
		}
		return -1
	}, s)
}
