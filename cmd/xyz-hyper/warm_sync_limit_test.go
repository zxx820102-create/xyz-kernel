package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	core "github.com/zxx820102-create/xyz-kernel/kernel"
)

// P2PLIM：同伴经 /p2p/sync（或 /api/sync-peer）推来的愿，要过和 /api/wish 同一道校验：
// 字数上限、控制字符、一次能灌进来的条数。修前同伴能绕过，修后被拒。

func peerWish(id, text string) core.CareWish {
	return core.CareWish{ID: id, AuthorID: "peerauthor", AuthorName: "远方的朋友", Text: text,
		CreatedAt: time.Now().Unix(), Status: "open", Clock: 1}
}

// pushToSync 把同伴的愿 POST 给 /p2p/sync，返回本机回给同伴的快照（里面就是本机现在收着的愿）。
func pushToSync(t *testing.T, h http.Handler, wishes ...core.CareWish) core.CareNodeState {
	t.Helper()
	peer := core.CareNodeState{NodeID: "peernode", Wishes: make(map[string]core.CareWish, len(wishes))}
	for _, w := range wishes {
		peer.Wishes[w.ID] = w
	}
	raw, err := json.Marshal(peer)
	if err != nil {
		t.Fatal(err)
	}
	var got core.CareNodeState
	if err := json.Unmarshal([]byte(warmRequest(t, h, http.MethodPost, "/p2p/sync", string(raw), http.StatusOK)), &got); err != nil {
		t.Fatal(err)
	}
	return got
}

func TestP2PSyncRejectsWhatWishAPIRejects(t *testing.T) {
	h, err := newWarmHumanAppHandler(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	bad := map[string]string{
		"too-long-2001": strings.Repeat("愿", 2001),
		"ctrl-nul":      "好好\x00生活",
		"ctrl-esc":      "好好\x1b[31m生活",
		"bidi-override": "好好\u202e生活",
		"ethics":        "Love cures.",
	}
	// 修前同伴推同样的文字会被收下；修后一条都不许进。
	var ws []core.CareWish
	i := 0
	for name, text := range bad {
		i++
		ws = append(ws, peerWish(fmt.Sprintf("bad%02d%s", i, name[:3]), text))
	}
	// 阳性对照：正常的愿必须仍被收下，免得“全拒”也算通过。
	ws = append(ws, peerWish("good0001", "一句正常的愿，愿你今晚好睡。"))
	got := pushToSync(t, h, ws...)
	if _, ok := got.Wishes["good0001"]; !ok {
		t.Fatal("正常的同伴愿被误拒了")
	}
	for _, w := range ws[:len(ws)-1] {
		if _, ok := got.Wishes[w.ID]; ok {
			t.Errorf("同伴推来的坏愿 %s 被收下了（%d 字）", w.ID, len([]rune(w.Text)))
		}
	}
	// 对照：同一批文字走 /api/wish 也必须是 400——两条路是同一道校验，不是各守各的。
	for name, text := range bad {
		body, _ := json.Marshal(map[string]string{"text": text})
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/api/wish", strings.NewReader(string(body)))
		req.Header.Set("Content-Type", "application/json")
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("/api/wish 对 %s 回了 %d，应为 400", name, rec.Code)
		}
	}
}

func TestP2PSyncRejectsBadNamesAndNotes(t *testing.T) {
	h, err := newWarmHumanAppHandler(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	name := peerWish("name0001", "名字里有控制字符")
	name.AuthorName = "朋友\x07"
	offer := peerWish("offr0001", "留言太长")
	offer.Status, offer.OfferBy, offer.OfferName, offer.OfferMessage, offer.Clock = "offered", "h1", "h", strings.Repeat("帮", 2001), 2
	thanks := peerWish("thnk0001", "谢语带控制字符")
	thanks.Status, thanks.OfferBy, thanks.OfferName, thanks.Clock = "confirmed", "h1", "h", 3
	thanks.GratitudeNote = "谢谢\x00"
	got := pushToSync(t, h, name, offer, thanks)
	for _, w := range []core.CareWish{name, offer, thanks} {
		if _, ok := got.Wishes[w.ID]; ok {
			t.Errorf("坏字段的同伴愿 %s 被收下了", w.ID)
		}
	}
}

func TestP2PSyncCapsFloodOfWishes(t *testing.T) {
	h, err := newWarmHumanAppHandler(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	const flood = 5000
	ws := make([]core.CareWish, 0, flood)
	for i := 0; i < flood; i++ {
		ws = append(ws, peerWish(fmt.Sprintf("flood%05d", i), "灌水的愿"))
	}
	got := pushToSync(t, h, ws...)
	if n := len(got.Wishes); n > 1000 {
		t.Fatalf("一次同步灌进 %d 条愿，上限应远小于 %d", n, flood)
	}
}

// /api/sync-peer 走的是“本机去拉对端、再合并”，对端回来的快照同样要过校验。
func TestSyncPeerRouteChecksWhatPeerSends(t *testing.T) {
	evil := core.CareNodeState{NodeID: "evilnode", Wishes: map[string]core.CareWish{
		"evil0001": peerWish("evil0001", strings.Repeat("愿", 2001)),
		"evil0002": peerWish("evil0002", "带\x00控制字符"),
		"good0002": peerWish("good0002", "对端的一句正常愿"),
	}}
	peer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(evil)
	}))
	defer peer.Close()
	t.Setenv("XYZ_SYNC_PEERS", peer.URL)
	h, err := newWarmHumanAppHandler(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	body, _ := json.Marshal(map[string]string{"peer_url": peer.URL})
	warmRequest(t, h, http.MethodPost, "/api/sync-peer", string(body), http.StatusOK)
	got := pushToSync(t, h) // 空同步只为读本机现状
	if _, ok := got.Wishes["good0002"]; !ok {
		t.Fatal("对端的正常愿被误拒了")
	}
	for _, id := range []string{"evil0001", "evil0002"} {
		if _, ok := got.Wishes[id]; ok {
			t.Errorf("/api/sync-peer 收下了对端的坏愿 %s", id)
		}
	}
}
