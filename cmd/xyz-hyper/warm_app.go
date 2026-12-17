package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	core "github.com/zxx820102-create/xyz-kernel/kernel"
)

// warmMethods：改状态的一律 POST（含阅后即焚的读取：读一次就销毁，是改状态）；纯读取用 GET。
var warmMethods = map[string]string{
	"/healthz":   http.MethodGet,
	"/api/state": http.MethodGet, "/api/export.xyz": http.MethodGet,
	"/api/wish": http.MethodPost, "/api/offer": http.MethodPost, "/api/confirm": http.MethodPost,
	"/api/bounty/post": http.MethodPost, "/api/guild/verify": http.MethodPost,
	"/api/dm/send": http.MethodPost, "/api/dm/read": http.MethodPost, "/api/dm/retract": http.MethodPost,
	"/api/guild/msg/send": http.MethodPost, "/api/guild/msg/read": http.MethodGet, "/api/guild/leave": http.MethodPost,
	"/api/exchange/list": http.MethodPost, "/api/exchange/order": http.MethodPost, "/api/exchange/accept": http.MethodPost,
	"/api/exchange/confirm": http.MethodPost, "/api/exchange/groupbuy": http.MethodPost,
	"/api/why/ask": http.MethodPost, "/api/why/trace": http.MethodGet,
	"/api/sync-peer": http.MethodPost, "/p2p/sync": http.MethodPost,
	core.SyncBucketsPath: http.MethodPost, core.SyncIndexPath: http.MethodPost,
	core.SyncPullPath: http.MethodPost, core.SyncPushPath: http.MethodPost,
}

// probeWritable 启动时探写：数据目录不可写就直接报错，别等用户写了心愿才悄悄丢。
func probeWritable(dir string) error {
	// 走和真实存盘一样的“写临时文件再改名”路径：只改已有文件的内容不需要目录可写，会漏判只读目录。
	p := filepath.Join(dir, ".write-probe")
	if err := core.AtomicWriteFile(p, []byte("ok\n"), 0o600); err != nil {
		return fmt.Errorf("数据目录不可写（%s）：%w", dir, err)
	}
	return nil
}

// persistFailed 判断是不是写盘失败（应回 500）而不是参数错误（400）。
func persistFailed(err error) bool {
	return errors.Is(err, core.ErrCarePersist)
}

func warmWriteError(w http.ResponseWriter, err error) {
	if errors.Is(err, core.ErrCareOfferChoice) {
		http.Error(w, err.Error(), http.StatusConflict)
		return
	}
	if persistFailed(err) {
		http.Error(w, "写盘失败，这次没有保存："+err.Error(), http.StatusInternalServerError)
		return
	}
	if errors.Is(err, core.ErrTooLong) {
		http.Error(w, "文字太长：最多 2000 个字", http.StatusRequestEntityTooLarge)
		return
	}
	http.Error(w, err.Error(), http.StatusBadRequest)
}

func newWarmHumanAppHandler(dataDir string) (http.Handler, error) {
	return newWarmAppWithClock(dataDir, time.Now)
}

func newWarmAppWithClock(dataDir string, now func() time.Time) (http.Handler, error) {
	dataDir, err := warmDataDir(dataDir)
	if err != nil {
		return nil, err
	}
	node, err := core.OpenP2PCareNode(dataDir, "我")
	if err != nil {
		return nil, err
	}
	if err := probeWritable(dataDir); err != nil {
		return nil, err
	}
	// F11：旧版留下的 0644 导出件收紧到 0600。
	_ = os.Chmod(filepath.Join(dataDir, "my-sovereign-pocket.xyz"), 0o600)
	core.SecurePrivateFile(filepath.Join(dataDir, "my-sovereign-pocket.xyz")) // WINACL：Windows 上 Chmod 不起作用

	mux := http.NewServeMux()
	mux.HandleFunc("/manifest.json", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/manifest+json")
		_, _ = w.Write([]byte(`{"name":"XYZ 星愿与互助","short_name":"XYZ","start_url":"/","display":"standalone","background_color":"#fbf7f0","theme_color":"#9a6414"}`))
	})
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"ok","sanctuary":"/sanctuary"}`))
	})
	mux.HandleFunc("/sanctuary", handleWarmSanctuary)
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(warmHumanAppHTML))
	})
	key, err := localHealingKey(filepath.Join(dataDir, "self-care"))
	if err != nil {
		return nil, err
	}
	self := warmSelfCare{node: node, key: key, now: now}
	mux.Handle("/api/self", self)
	registerWarmWishRoutes(mux, node, self)
	if err := registerWarmCommunityRoutes(mux, node, dataDir); err != nil {
		return nil, err
	}
	registerWarmPeerRoutes(mux, node, dataDir)
	return onlyMethods(mux, warmMethods), nil
}

// warmConfirmedCount counts confirmed REAL mutual aid: the maker signed a receipt and the
// helper is another node. Helping and confirming on one machine never counts.
func warmConfirmedCount(list []core.CareWish) int {
	n := 0
	for _, w := range list {
		if core.RealHelp(w) {
			n++
		}
	}
	return n
}

// warmDefaultGratitude fills an empty reply so the helper's page never shows a blank one.
const warmDefaultGratitude = "谢谢你，这份帮助我收到了。"

// The two example rows older builds seeded into the bounty and guild boards.
const (
	warmDemoBountyTitle = "一起整理一份中英双语《日常急救与安心指南》"
	warmDemoGuildTitle  = "梳理细胞自噬与昼夜节律修复证据"
)

// warmWarmthText is the one sentence shown in the page header. With zero confirmed
// mutual-aid events it states that fact instead of printing the starting index.
func warmWarmthText(loveIndex float64, list []core.CareWish) string {
	n := warmConfirmedCount(list)
	if n == 0 {
		return "还没有真实互助"
	}
	return fmt.Sprintf("此刻温暖指数 %.2f · 已确认 %d 份真实互助", loveIndex, n)
}

// warmCreditsText formats the balance exactly as /api/state reports it (my_credits).
func warmCreditsText(balance float64) string {
	value := strings.TrimRight(fmt.Sprintf("%.4f", balance), "0")
	if strings.HasSuffix(value, ".") {
		value += "0"
	}
	return "我的可用积分：" + value
}

// warmTimebankText is the mutual-aid credit this node earned by helping others, keyed by its node id.
func warmTimebankText(balance float64) string {
	return fmt.Sprintf("我帮人得到的互助积分：%.1f", balance)
}

func saveWarmJSON(path string, value any) error {
	raw, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	return core.AtomicWriteFile(path, raw, 0o600)
}

func registerWarmWishRoutes(mux *http.ServeMux, node *core.P2PCareNode, self warmSelfCare) {
	lineage := loadWishLineage() // nil unless this machine's switch is on
	mux.HandleFunc("/api/wish", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Author string `json:"author"`
			Text   string `json:"text"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || strings.TrimSpace(req.Text) == "" {
			http.Error(w, "请写下一句心愿", http.StatusBadRequest)
			return
		}
		cw, err := node.PostWarmWish(strings.TrimSpace(req.Author), strings.TrimSpace(req.Text))
		if err != nil {
			warmWriteError(w, err)
			return
		}
		if localWarmRequest(r) {
			w.Header().Set("Cache-Control", "no-store")
			w.Header().Set("X-Warm-Self", self.token(cw))
		}
		// The wish is already saved: if the lineage cannot be attached, answer as if the switch were off.
		body, err := wishResponse(cw, lineage)
		if err != nil {
			body = cw
		}
		_ = json.NewEncoder(w).Encode(body)
	})

	mux.HandleFunc("/api/offer", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			WishID  string `json:"wish_id"`
			Helper  string `json:"helper"`
			Source  string `json:"source"`
			Message string `json:"message"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.WishID == "" {
			http.Error(w, "参数不完整", http.StatusBadRequest)
			return
		}
		helper := strings.TrimSpace(req.Helper)
		if helper == "" {
			helper = "一位同行者"
		}
		msg := strings.TrimSpace(req.Message)
		if msg == "" {
			msg = "我愿意来帮一把！"
		}
		if own, ok := node.Wish(req.WishID); ok && own.AuthorID == node.ID() && self.authorized(r, own) {
			http.Error(w, "不能给自己的愿伸手", http.StatusForbidden)
			return
		}
		if req.Source != "" {
			snap, _ := node.Snapshot()
			src, ok := snap.Wishes[req.Source]
			if !localWarmRequest(r) || !ok || !self.authorized(r, src) {
				http.Error(w, "仅限本人传递", 403)
				return
			}
		}
		cw, err := node.OfferWarmHelp(req.WishID, helper, msg, req.Source)
		if err != nil {
			warmWriteError(w, err)
			return
		}
		_ = json.NewEncoder(w).Encode(cw)
	})

	mux.HandleFunc("/api/confirm", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			WishID    string          `json:"wish_id"`
			Gratitude string          `json:"gratitude"`
			Choice    *core.CareOffer `json:"choice"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.WishID == "" {
			http.Error(w, "参数不完整", http.StatusBadRequest)
			return
		}
		wish, ok := node.Wish(req.WishID)
		if ok && (!localWarmRequest(r) || wish.AuthorID != node.ID() || !self.authorized(r, wish)) {
			http.Error(w, "仅限许愿时的那个浏览器确认", http.StatusForbidden)
			return
		}
		gratitude := strings.TrimSpace(req.Gratitude)
		if gratitude == "" {
			gratitude = warmDefaultGratitude
		}
		var cw core.CareWish
		var err error
		if req.Choice == nil {
			cw, err = node.ConfirmWarmCare(req.WishID, gratitude)
		} else {
			cw, err = node.ConfirmWarmOffer(req.WishID, gratitude, req.Choice)
		}
		if err != nil {
			warmWriteError(w, err)
			return
		}
		_ = json.NewEncoder(w).Encode(cw)
	})
}

func registerWarmCommunityRoutes(mux *http.ServeMux, node *core.P2PCareNode, dataDir string) error {
	// The state endpoint reads all three collections under the same lock as their writers.
	var mu sync.Mutex
	bountyPath := filepath.Join(dataDir, "bounties.json")
	bounties, err := loadWarmBounties(bountyPath)
	if err != nil {
		return err
	}
	guildPath := filepath.Join(dataDir, "guild_tasks.json")
	guild, err := loadWarmGuild(guildPath)
	if err != nil {
		return err
	}
	dm, _ := core.NewDirectChannel("我", "挚友")
	commons, err := newWarmCommons(dataDir, node)
	if err != nil {
		return err
	}
	commons.registerExchange(mux)
	commons.registerWhy(mux)

	// Capture the variables, not their values. Their readers and the save-and-replace
	// writers must use the same lock, including pointer loads before serialization.
	currentBooks := func() (*core.CareBountyBook, *core.ExplorationGuild) {
		return bounties, guild
	}
	mux.HandleFunc("/api/state", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(buildWarmStatePayload(node, &mu, currentBooks, dm, commons))
	})

	mux.HandleFunc("/api/bounty/post", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Title  string  `json:"title"`
			Amount float64 `json:"amount"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Title == "" || req.Amount <= 0 {
			http.Error(w, "请输入悬赏标题与积分", http.StatusBadRequest)
			return
		}
		mu.Lock()
		next := stageWarmBounty(bounties)
		bt, err := next.PostBounty("我", req.Title, req.Amount, time.Now().Unix(), time.Now().Unix()+86400*7, 3600)
		if err == nil {
			if sErr := saveWarmJSON(bountyPath, next); sErr != nil {
				mu.Unlock()
				http.Error(w, "写盘失败，这次没有保存："+sErr.Error(), http.StatusInternalServerError)
				return
			}
			bounties = next
		}
		mu.Unlock()
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		_ = json.NewEncoder(w).Encode(bt)
	})

	mux.HandleFunc("/api/guild/verify", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			TaskID string `json:"task_id"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "bad req", http.StatusBadRequest)
			return
		}
		mu.Lock()
		next := stageWarmTask(guild, req.TaskID)
		err := next.VerifyTaskComplete(req.TaskID, "我")
		if err == nil {
			if sErr := saveWarmJSON(guildPath, next.Tasks); sErr != nil {
				mu.Unlock()
				http.Error(w, "写盘失败，这次没有保存："+sErr.Error(), http.StatusInternalServerError)
				return
			}
			guild = next
		}
		mu.Unlock()
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]bool{"ok": true})
	})

	registerWarmGuildChatRoutes(mux, &mu, func() *core.GroupCircle { return guild.Circle })
	registerWarmDMRoutes(mux, &mu, dm)
	return nil
}

func warmDataDir(dir string) (string, error) {
	if strings.TrimSpace(dir) != "" {
		return dir, nil
	}
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "xyz", "warm-app"), nil
}
