package main

import (
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	core "github.com/zxx820102-create/xyz-kernel/kernel"
)

// warmSelfID 是本机这位用户在私信和公会群聊里的名字；所有“只有本人能做”的检查都按它核。
const warmSelfID = "我"

func buildWarmStatePayload(node *core.P2PCareNode, mu *sync.Mutex, currentBooks func() (*core.CareBountyBook, *core.ExplorationGuild), dm *core.DirectChannel, commons *warmCommons) map[string]any {
	snap, list := node.Snapshot()
	mu.Lock()
	bounties, guild := currentBooks()
	var btList []*core.CareBounty
	for _, bt := range bounties.Bounties {
		btList = append(btList, bt)
	}
	var taskList []*core.GuildTask
	for _, t := range guild.Tasks {
		taskList = append(taskList, t)
	}
	var dmItems []map[string]any
	for _, m := range dm.Messages {
		dmItems = append(dmItems, map[string]any{"id": m.ID, "sender": m.SenderID, "burn": m.BurnAfterRead, "retracted": m.Retracted})
	}
	myBal := bounties.Balances["我"]
	circleEpoch, circleJoined := guild.Circle.Epoch, guild.Circle.Members[warmSelfID]
	mu.Unlock()
	var realIDs, demoIDs []string
	for _, wi := range list {
		if core.RealHelp(wi) {
			realIDs = append(realIDs, wi.ID)
		}
		if core.IsDemoWish(wi) {
			demoIDs = append(demoIDs, wi.ID)
		}
	}
	myTimebank := snap.TimebankCredits[snap.NodeID]
	out := map[string]any{
		"node_id":          snap.NodeID,
		"love_index":       snap.LoveIndex,
		"timebank_credits": snap.TimebankCredits,
		"my_credits":       myBal,
		"my_credits_text":  warmCreditsText(myBal),
		"my_timebank":      myTimebank,
		"my_timebank_text": warmTimebankText(myTimebank),
		"real_help_ids":    realIDs,
		"demo_wish_ids":    demoIDs,
		"demo_titles":      []string{warmDemoBountyTitle, warmDemoGuildTitle},
		"confirmed_helps":  warmConfirmedCount(list),
		"warmth_text":      warmWarmthText(snap.LoveIndex, list),
		"wishes":           list,
		"bounties":         btList,
		"guild_topic":      guild.Topic,
		"guild_tasks":      taskList,
		"dm_messages":      dmItems,
		"guild_epoch":      circleEpoch,
		"guild_joined":     circleJoined,
		"sync_ready":       strings.TrimSpace(os.Getenv(syncPeersEnv)) != "", // 没设好名单时，页面不摆出一定会被拒的同步框
	}
	for k, v := range commons.stateFields() {
		out[k] = v
	}
	return out
}

// registerWarmGuildChatRoutes 把公会已经建好的 E2EE 群聊（每个 guild 一个 GroupCircle）接成收、发、退出。
// 收发都以 warmSelfID 的身份：退出的人立刻不在册，换代钥，之后既发不了也读不了（含退出前发的旧消息）。
// 群聊只在内存里：钥匙每次启动重新生成，所以旧密文落盘没有意义，也就不落盘。
func registerWarmGuildChatRoutes(mux *http.ServeMux, mu *sync.Mutex, circle func() *core.GroupCircle) {
	mux.HandleFunc("/api/guild/msg/send", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Text string `json:"text"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || strings.TrimSpace(req.Text) == "" {
			http.Error(w, "请输入消息", http.StatusBadRequest)
			return
		}
		if utf8.RuneCountInString(req.Text) > core.MaxTextRunes {
			warmWriteError(w, core.ErrTooLong)
			return
		}
		mu.Lock()
		c := circle()
		if len(c.Messages) >= maxGuildMessages {
			mu.Unlock()
			http.Error(w, "群聊暂存已满", http.StatusTooManyRequests)
			return
		}
		msg, err := c.SendGroupMessage(warmSelfID, []byte(req.Text))
		epoch := c.Epoch
		mu.Unlock()
		if err != nil {
			http.Error(w, "你已不在这个群里", http.StatusForbidden)
			return
		}
		writeWarmJSON(w, map[string]any{"id": msg.ID, "epoch": epoch})
	})

	mux.HandleFunc("/api/guild/msg/read", func(w http.ResponseWriter, r *http.Request) {
		id := r.URL.Query().Get("id")
		mu.Lock()
		c := circle()
		var msg *core.EncryptedMessage
		for _, m := range c.Messages {
			if m.ID == id {
				msg = m
				break
			}
		}
		var plain []byte
		var err error
		if msg != nil {
			plain, err = c.ReadGroupMessage(warmSelfID, msg)
		}
		mu.Unlock()
		switch {
		case msg == nil:
			http.Error(w, "没有这条群消息", http.StatusNotFound)
		case err != nil:
			http.Error(w, "你已不在这个群里，读不了这条消息", http.StatusForbidden)
		default:
			writeWarmJSON(w, map[string]any{"sender": msg.SenderID, "epoch": msg.Epoch, "plaintext": string(plain)})
		}
	})

	mux.HandleFunc("/api/guild/leave", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			MemberID string `json:"member_id"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		// 只能自己退出；没有群主踢人的路径。
		if m := strings.TrimSpace(req.MemberID); m != "" && m != warmSelfID {
			http.Error(w, "只能自己退出，不能替别人退出", http.StatusForbidden)
			return
		}
		mu.Lock()
		c := circle()
		err := c.LeaveMember(warmSelfID)
		epoch := c.Epoch
		mu.Unlock()
		if err != nil {
			http.Error(w, "你已不在这个群里", http.StatusConflict)
			return
		}
		writeWarmJSON(w, map[string]any{"ok": true, "epoch": epoch})
	})
}

func registerWarmDMRoutes(mux *http.ServeMux, mu *sync.Mutex, dm *core.DirectChannel) {
	dmLog := map[string]*core.EncryptedMessage{}
	mux.HandleFunc("/api/dm/send", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Text string `json:"text"`
			Burn bool   `json:"burn"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || strings.TrimSpace(req.Text) == "" {
			http.Error(w, "请输入消息", http.StatusBadRequest)
			return
		}
		mu.Lock()
		msg, err := dm.SendEphemeral("我", []byte(req.Text), req.Burn, 0)
		if err == nil {
			dmLog[msg.ID] = msg
		}
		mu.Unlock()
		if err != nil {
			warmWriteError(w, err)
			return
		}
		writeWarmJSON(w, map[string]any{"id": msg.ID, "burn": msg.BurnAfterRead})
	})

	mux.HandleFunc("/api/dm/read", func(w http.ResponseWriter, r *http.Request) {
		id := r.URL.Query().Get("id")
		mu.Lock()
		msg := dmLog[id]
		plain, err := dm.ReadAt(msg, time.Now().Unix())
		mu.Unlock()
		if err != nil {
			http.Error(w, "这条已经看过或删掉了", http.StatusGone)
			return
		}
		writeWarmJSON(w, map[string]string{"plaintext": string(plain)})
	})

	// 撤回：只有发件人能撤，撤了密文当场抹零（忘得掉），之后读它回 410。
	mux.HandleFunc("/api/dm/retract", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ID string `json:"id"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.ID == "" {
			http.Error(w, "请指明要撤回的消息", http.StatusBadRequest)
			return
		}
		mu.Lock()
		err := dm.RetractMessage(req.ID, warmSelfID)
		mu.Unlock()
		switch {
		case err == nil:
			writeWarmJSON(w, map[string]any{"id": req.ID, "retracted": true})
		case strings.HasPrefix(err.Error(), "ERR_ONLY_SENDER_MAY_RETRACT"):
			http.Error(w, "只有发件人能撤回", http.StatusForbidden)
		default:
			http.Error(w, "没有这条消息", http.StatusNotFound)
		}
	})
}

// Match the parsed origin only. Credentials may be supplied for Basic auth,
// but paths, queries and fragments are never part of a peer base URL.
func allowedPeer(raw, allow string) (string, bool) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Hostname() == "" || (u.Scheme != "https" && u.Scheme != "http") {
		return "", false
	}
	if (u.Path != "" && u.Path != "/") || u.RawPath != "" || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
		return "", false
	}
	u.Path = ""
	origin := u.Scheme + "://" + u.Host
	for _, entry := range strings.Split(allow, ",") {
		if strings.TrimSuffix(strings.TrimSpace(entry), "/") == origin {
			return u.String(), true
		}
	}
	return "", false
}

const syncPeersEnv = "XYZ_SYNC_PEERS"

func registerWarmPeerRoutes(mux *http.ServeMux, node *core.P2PCareNode, dataDir string) {
	allow := os.Getenv(syncPeersEnv)
	mux.HandleFunc("/p2p/sync", node.SyncHandler)
	mux.HandleFunc(core.SyncBucketsPath, node.SyncBucketsHandler)
	mux.HandleFunc(core.SyncIndexPath, node.SyncIndexHandler)
	mux.HandleFunc(core.SyncPullPath, node.SyncPullHandler)
	mux.HandleFunc(core.SyncPushPath, node.SyncPushHandler)
	mux.HandleFunc("/api/sync-peer", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			PeerURL string `json:"peer_url"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || strings.TrimSpace(req.PeerURL) == "" {
			http.Error(w, "请输入好友节点地址", http.StatusBadRequest)
			return
		}
		peer, ok := allowedPeer(req.PeerURL, allow)
		if !ok {
			http.Error(w, "这个地址不在允许的名单里。名单由启动程序的人用 "+syncPeersEnv+" 设定", http.StatusForbidden)
			return
		}
		changed, err := node.SyncWithPeer(peer)
		if persistFailed(err) {
			warmWriteError(w, err)
			return
		}
		if err != nil {
			http.Error(w, "没有同步成功，请检查地址，以及对方那台电脑的口令", http.StatusBadGateway)
			return
		}
		writeWarmJSON(w, map[string]any{"synced_changes": changed})
	})

	mux.HandleFunc("/api/export.xyz", func(w http.ResponseWriter, r *http.Request) {
		// F11：导出件放进 0700 子目录，写完立刻收紧到 0600（底层胶囊默认 0644，不动它）。
		exportDir := filepath.Join(dataDir, "exports")
		if err := core.MkdirPrivate(exportDir); err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		out := filepath.Join(exportDir, "my-sovereign-pocket.xyz")
		if _, err := node.ExportPocketXYZ(out); err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		if err := os.Chmod(out, 0o600); err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		core.SecurePrivateFile(out) // WINACL：旧文件被覆盖时 ACL 可能是旧的，再收紧一次
		raw, err := os.ReadFile(out)
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Disposition", `attachment; filename="my-sovereign-pocket.xyz"`)
		_, _ = w.Write(raw)
	})
}
