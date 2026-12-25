package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"

	core "github.com/zxx820102-create/xyz-kernel/kernel"
	"github.com/zxx820102-create/xyz-kernel/kernel/healing"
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
	key    [32]byte
	down   sync.Once
	downEr error
}

const defaultHealAddr = "127.0.0.1:8799"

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
	return &HealingPortalServer{sea: sea, pid: pid, dir: dataDir, key: key}, nil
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

// rejectEthics 在写入前过 healing.EthicsCheck（和暖心页 kernel/care_weave.go 同一条约定）：
// 命中医疗承诺类说法就回 422、沿用现有拒绝文字，不落盘、不登记。命中返回 true，调用方直接 return。
func rejectEthics(w http.ResponseWriter, texts ...string) bool {
	for _, t := range texts {
		if err := healing.EthicsCheck(t); err != nil {
			http.Error(w, err.Error(), http.StatusUnprocessableEntity)
			return true
		}
	}
	return false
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
	if rejectEthics(w, req.HelperID) {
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
	if rejectEthics(w, req.Tag, req.HelperID) {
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
		ID  string `json:"id"`
		All bool   `json:"all"` // 同一句既公开过又留了一份给自己时，两份都删；不带就只撤公开的那份
	}
	if !decodeHealJSON(w, r, &req) {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	err := s.sea.WithdrawWishDurable(req.ID, healOwnerID)
	if err == nil && req.All {
		if again := s.sea.WithdrawWishDurable(req.ID, healOwnerID); again != nil && !strings.Contains(again.Error(), "ERR_WISH_NOT_FOUND") {
			err = again
		}
	}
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
		// 门户只有下面登记的路由。别的 /api/* 回 404，不能落到首页 HTML 上假装成功。
		if strings.HasPrefix(r.URL.Path, "/api/") {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(healingPortalHTML))
	})
	mux.HandleFunc("/api/wishes", func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		defer s.mu.Unlock()
		// 公开愿以愿之海为准（启动时已从日志回放、按 ID 去重），不在内存里另存一份
		wishes := s.sea.PublicWishes()
		writeHealJSON(w, map[string]any{
			"public_root":  s.sea.PublicRootHex(),
			"shield_bits":  s.pid.CurrentBits(),
			"public_count": len(wishes),
			"wishes":       wishes,
		})
	})
	mux.HandleFunc("/api/wall-pulse", func(w http.ResponseWriter, r *http.Request) {
		writeHealJSON(w, map[string]string{"line": wallPulseLine()})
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
		if rejectEthics(w, text) {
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
		if !cw.Public && localWarmRequest(r) {
			w.Header().Set("Cache-Control", "no-store")
			w.Header().Set(privateTokenHeader, s.privateToken(cw.ID))
		}
		writeHealJSON(w, map[string]any{
			"ok":          true,
			"id":          cw.ID,
			"public":      cw.Public, // 同一句已经公开过的，再选「只给自己」也还是公开的，照实说
			"public_root": s.sea.PublicRootHex(),
			"shield_bits": s.pid.CurrentBits(),
		})
	})
	mux.HandleFunc("/api/confirm", s.handleConfirm)
	mux.HandleFunc("/api/offer", s.handleOffer)
	mux.HandleFunc("/api/read", s.handleRead)
	mux.HandleFunc("/api/private", s.handlePrivate)
	mux.HandleFunc("/api/match", s.handleMatch)
	mux.HandleFunc("/api/withdraw", s.handleWithdraw)
	mux.HandleFunc("/api/export.xyz", s.handleExport)
	return onlyMethods(mux, map[string]string{
		"/api/wish":       http.MethodPost,
		"/api/confirm":    http.MethodPost,
		"/api/offer":      http.MethodPost,
		"/api/private":    http.MethodPost,
		"/api/withdraw":   http.MethodPost,
		"/api/match":      http.MethodGet,
		"/api/read":       http.MethodGet,
		"/api/export.xyz": http.MethodGet,
	})
}
