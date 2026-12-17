package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	core "github.com/zxx820102-create/xyz-kernel/kernel"
)

// A2PROD：产品视角审计第 1/2/4/5 件的反例。两个真实 handler 经回环互相同步，
// 每个请求都带同源 Origin，和浏览器一样走 localWarmRequest。
type a2Node struct {
	srv  *httptest.Server
	base string
	dir  string
}

func a2Pair(t *testing.T) (*a2Node, *a2Node) {
	t.Helper()
	mk := func() *a2Node {
		s := httptest.NewUnstartedServer(nil)
		t.Cleanup(s.Close)
		return &a2Node{srv: s, base: "http://" + s.Listener.Addr().String(), dir: t.TempDir()}
	}
	a, b := mk(), mk()
	t.Setenv("XYZ_SYNC_PEERS", a.base+","+b.base)
	for _, n := range []*a2Node{a, b} {
		h, err := newWarmHumanAppHandler(n.dir)
		if err != nil {
			t.Fatal(err)
		}
		n.srv.Config.Handler = h
		n.srv.Start()
	}
	return a, b
}

func (n *a2Node) do(t *testing.T, method, path, token string, body any) (int, http.Header, []byte) {
	t.Helper()
	var rd io.Reader
	if body != nil {
		raw, _ := json.Marshal(body)
		rd = bytes.NewReader(raw)
	}
	req, _ := http.NewRequest(method, n.base+path, rd)
	req.Header.Set("Origin", n.base)
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("X-Warm-Self", token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, resp.Header, raw
}

func (n *a2Node) state(t *testing.T) map[string]any {
	t.Helper()
	code, _, raw := n.do(t, "GET", "/api/state", "", nil)
	var st map[string]any
	if code != 200 || json.Unmarshal(raw, &st) != nil {
		t.Fatalf("state %d %s", code, raw)
	}
	return st
}

func (n *a2Node) wish(t *testing.T, st map[string]any, id string) map[string]any {
	t.Helper()
	for _, w := range st["wishes"].([]any) {
		if m := w.(map[string]any); m["id"] == id {
			return m
		}
	}
	return nil
}

func (n *a2Node) sync(t *testing.T, from *a2Node) float64 {
	t.Helper()
	code, _, raw := n.do(t, "POST", "/api/sync-peer", "", map[string]string{"peer_url": from.base})
	var r struct {
		Changed float64 `json:"synced_changes"`
	}
	if code != 200 || json.Unmarshal(raw, &r) != nil {
		t.Fatalf("sync %d %s", code, raw)
	}
	return r.Changed
}

func (n *a2Node) post(t *testing.T, text string) (string, string) {
	t.Helper()
	code, h, raw := n.do(t, "POST", "/api/wish", "", map[string]string{"author": "阿明", "text": text})
	var w core.CareWish
	if code != 200 || json.Unmarshal(raw, &w) != nil || h.Get("X-Warm-Self") == "" {
		t.Fatalf("wish %d %s", code, raw)
	}
	return w.ID, h.Get("X-Warm-Self")
}

// 第 1 件：同一台机自己许愿、自己帮、自己确认，不算真实互助。
func TestA2P1SelfHelpIsNotRealMutualAid(t *testing.T) {
	a, _ := a2Pair(t)
	before := a.state(t)
	id, tok := a.post(t, "我自己的愿")
	// 愿主浏览器（带凭证）对自己的愿伸手：一律拒。
	if code, _, _ := a.do(t, "POST", "/api/offer", tok, map[string]string{"wish_id": id, "helper": "我", "message": "我帮我"}); code != 403 {
		t.Errorf("愿主对自己的愿 offer：状态 %d，要 403", code)
	}
	// 没带凭证的本机代帮仍可发生（比如同机的另一个人），但确认必须有原浏览器凭证。
	if code, _, _ := a.do(t, "POST", "/api/offer", "", map[string]string{"wish_id": id, "helper": "同机的人", "message": "x"}); code != 200 {
		t.Fatalf("本机代帮 offer 状态 %d", code)
	}
	if code, _, _ := a.do(t, "POST", "/api/confirm", "", map[string]string{"wish_id": id, "gratitude": "谢"}); code != 403 {
		t.Errorf("不带凭证的 confirm：状态 %d，要 403", code)
	}
	if code, _, _ := a.do(t, "POST", "/api/confirm", "forged-token", map[string]string{"wish_id": id, "gratitude": "谢"}); code != 403 {
		t.Errorf("伪造凭证的 confirm：状态 %d，要 403", code)
	}
	if code, _, raw := a.do(t, "POST", "/api/confirm", tok, map[string]string{"wish_id": id, "gratitude": "谢"}); code != 200 {
		t.Fatalf("带凭证 confirm：%d %s", code, raw)
	}
	after := a.state(t)
	if after["confirmed_helps"] != float64(0) {
		t.Errorf("自帮自确认后 confirmed_helps=%v，要 0", after["confirmed_helps"])
	}
	if after["love_index"] != before["love_index"] {
		t.Errorf("自帮自确认抬高了温暖指数：%v -> %v", before["love_index"], after["love_index"])
	}
	if m, _ := after["timebank_credits"].(map[string]any); len(m) != 0 {
		t.Errorf("自帮自确认发了互助积分：%v", m)
	}
	if txt, _ := after["warmth_text"].(string); !strings.Contains(txt, "还没有真实互助") {
		t.Errorf("页头：%v", after["warmth_text"])
	}
}

// 第 1/2/5 件：两个节点的真实路径照旧走通，回信原文到帮手页，积分记到帮手的 NodeID 名下，对端伪造不生效。
func TestA2TwoNodeRealHelpReplyAndCredits(t *testing.T) {
	a, b := a2Pair(t)
	id, tok := a.post(t, "这周很累，想听一句鼓励")
	if n := b.sync(t, a); n < 1 {
		t.Fatalf("B 没拉到愿：%v", n)
	}
	bState := b.state(t)
	bID := bState["node_id"].(string)
	if code, _, raw := b.do(t, "POST", "/api/offer", "", map[string]string{"wish_id": id, "helper": "小陈", "message": "抱抱"}); code != 200 {
		t.Fatalf("B offer %d %s", code, raw)
	}
	b.sync(t, a) // B 把这份心推回 A
	reply := "谢谢你小陈，这句话我记住了"
	if code, _, raw := a.do(t, "POST", "/api/confirm", tok, map[string]string{"wish_id": id, "gratitude": reply}); code != 200 {
		t.Fatalf("A confirm %d %s", code, raw)
	}
	as := a.state(t)
	if as["confirmed_helps"] != float64(1) || as["love_index"].(float64) <= 100 {
		t.Errorf("A 端真实互助 confirmed=%v love=%v", as["confirmed_helps"], as["love_index"])
	}
	if want := fmt.Sprintf("此刻温暖指数 %.2f · 已确认 1 份真实互助", as["love_index"].(float64)); as["warmth_text"] != want {
		t.Errorf("A 页头 %q，要 %q", as["warmth_text"], want)
	}
	b.sync(t, a)
	bs := b.state(t)
	w := b.wish(t, bs, id)
	if w == nil || w["status"] != "confirmed" || w["gratitude_note"] != reply {
		t.Fatalf("B 没收到回信原文：%v", w)
	}
	if bs["confirmed_helps"] != float64(1) {
		t.Errorf("B confirmed_helps=%v", bs["confirmed_helps"])
	}
	credits, _ := bs["timebank_credits"].(map[string]any)
	if credits[bID] != float64(1) || len(credits) != 1 {
		t.Errorf("积分要记在帮手 NodeID 名下：%v（B=%s）", credits, bID)
	}
	if bs["my_timebank"] != float64(1) {
		t.Errorf("B 的互助积分 my_timebank=%v，帮完要多 1.0", bs["my_timebank"])
	}
	if txt, _ := bs["my_timebank_text"].(string); !strings.Contains(txt, "1.0") {
		t.Errorf("my_timebank_text=%v", bs["my_timebank_text"])
	}
	// 设了 XYZ_TEST_CHROME 就真渲染 B 的页面：回信原文要出现在 DOM 里。
	if chrome := os.Getenv("XYZ_TEST_CHROME"); chrome != "" {
		ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
		defer cancel()
		dom, err := exec.CommandContext(ctx, chrome, "--headless", "--disable-background-networking", "--no-first-run", "--user-data-dir="+t.TempDir(), "--virtual-time-budget=4000", "--dump-dom", b.base).Output()
		if err != nil || !strings.Contains(string(dom), "许愿人的回信：") || !strings.Contains(string(dom), reply) {
			t.Errorf("B 页面渲染后没有看到愿主的回信原文：err=%v", err)
		}
	}
	// 悬赏余额口径不动。
	if bs["my_credits"] != float64(70) {
		t.Errorf("my_credits（悬赏余额）口径被改了：%v", bs["my_credits"])
	}
	// 对端伪造：任意名 999 + 任意温暖指数，合并后不生效。
	forged := core.CareNodeState{NodeID: "ffffffffffffffff", Wishes: map[string]core.CareWish{},
		TimebankCredits: map[string]float64{"任意名": 999, bID: 999}, LoveIndex: 1e9}
	raw, _ := json.Marshal(forged)
	if code, _, _ := b.do(t, "POST", "/p2p/sync", "", json.RawMessage(raw)); code != 200 {
		t.Fatalf("forged sync %d", code)
	}
	fs := b.state(t)
	fc, _ := fs["timebank_credits"].(map[string]any)
	if _, bad := fc["任意名"]; bad || fc[bID] != float64(1) || fs["love_index"].(float64) > 1000 {
		t.Errorf("伪造生效了：credits=%v love=%v", fc, fs["love_index"])
	}
}

// 第 2 件：回信不再是写死的套话，页面渲染它。
func TestA2P2GratitudeIsTypedAndRendered(t *testing.T) {
	if strings.Contains(warmHumanAppHTML, "非常感谢你的温暖帮助") {
		t.Error("UI 里还有写死的回信套话")
	}
	for _, want := range []string{"gratitude_note", "许愿人的回信"} {
		if !strings.Contains(warmHumanAppHTML, want) {
			t.Errorf("UI 没有 %q", want)
		}
	}
	i := strings.Index(warmHumanAppHTML, "async function confirmCare")
	j := strings.Index(warmHumanAppHTML[i:], "async function postBounty")
	if i < 0 || j < 0 {
		t.Fatal("找不到 confirmCare")
	}
	fn := warmHumanAppHTML[i : i+j]
	for _, want := range []string{"prompt(", "X-Warm-Self"} {
		if !strings.Contains(fn, want) {
			t.Errorf("confirmCare 缺 %q", want)
		}
	}
	// 愿主什么也不写：服务端补一句默认话，回信栏不会空着。
	a, _ := a2Pair(t)
	id, tok := a.post(t, "愿")
	a.do(t, "POST", "/api/offer", "", map[string]string{"wish_id": id, "message": "x"})
	_, _, raw := a.do(t, "POST", "/api/confirm", tok, map[string]string{"wish_id": id})
	var w core.CareWish
	if json.Unmarshal(raw, &w) != nil || strings.TrimSpace(w.GratitudeNote) == "" {
		t.Errorf("空回信没有默认句：%s", raw)
	}
}

// 第 3 件：heal 门户不存在的 /api/* 一律 404，不再回一页 HTML 假装成功。
func TestA2P3HealUnknownAPIIs404(t *testing.T) {
	srv, err := NewHealingPortalServer(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { srv.sea.Close() })
	h := srv.Handler()
	for _, p := range []string{"/api/heart", "/api/does-not-exist", "/api/reply"} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest("POST", p, strings.NewReader("{}"))
		req.Header.Set("Content-Type", "application/json")
		h.ServeHTTP(rec, req)
		if rec.Code != 404 {
			t.Errorf("POST %s = %d，要 404", p, rec.Code)
		}
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/", nil))
	if rec.Code != 200 {
		t.Errorf("首页 %d", rec.Code)
	}
}

// 第 4 件：演示愿不写库、不同步、不计数，页面标"示例"。
func TestA2P4DemoWishesNeverSync(t *testing.T) {
	a, b := a2Pair(t)
	st := a.state(t)
	if n := len(st["wishes"].([]any)); n != 0 {
		t.Errorf("新节点库里有 %d 条自带的演示愿，要 0", n)
	}
	a.post(t, "一条真愿")
	if got := b.sync(t, a); got != 1 {
		t.Errorf("新节点拉取 synced_changes=%v，只该算 1 条真愿", got)
	}
	for _, want := range []string{"示例", "本机演示"} {
		if !strings.Contains(warmHumanAppHTML, want) {
			t.Errorf("页面没有 %q 字样", want)
		}
	}
}

// 旧版已经写进库里的两条演示愿：不改库，但读出来带 demo 标记、不进同步、不计数。
func TestA2P4LegacyDemoWishesStayLocal(t *testing.T) {
	dir := t.TempDir()
	node, err := core.OpenP2PCareNode(dir, "我")
	if err != nil {
		t.Fatal(err)
	}
	legacy, err := node.PostWish("远方的朋友", "最近连续加班有点累，希望能收到一句温暖的鼓励，也祝读到这句话的人今晚睡个好觉。")
	if err != nil {
		t.Fatal(err)
	}
	h, err := newWarmHumanAppHandler(dir)
	if err != nil {
		t.Fatal(err)
	}
	var st struct {
		Wishes []map[string]any `json:"wishes"`
		Demo   []string         `json:"demo_wish_ids"`
	}
	_ = json.Unmarshal([]byte(warmRequest(t, h, "GET", "/api/state", "", 200)), &st)
	if len(st.Wishes) != 1 || len(st.Demo) != 1 || st.Demo[0] != legacy.ID {
		t.Fatalf("旧演示愿要列进 demo_wish_ids：%v %v", st.Wishes, st.Demo)
	}
	body := warmRequest(t, h, "POST", "/p2p/sync", "{}", 200)
	if strings.Contains(body, legacy.ID) {
		t.Error("演示愿被发给了对端")
	}
	if _, err := os.Stat(filepath.Join(dir, "care_node_state.json")); err != nil {
		t.Fatal(err)
	}
}
