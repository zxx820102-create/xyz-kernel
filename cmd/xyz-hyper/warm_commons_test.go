package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	core "github.com/zxx820102-create/xyz-kernel/kernel"
)

// 这一批 E2E 都从真入口（口令守卫 + 只收同源 JSON POST 的方法表 + 暖心页路由）进去，
// 不绕过 guardWithToken：没有口令的请求在每条新路由上都要被拦下。
const warmCommonsToken = "warm-commons-test-token-0123456789"

func commonsApp(t *testing.T, dir string) http.Handler {
	t.Helper()
	h, err := newWarmHumanAppHandler(dir)
	if err != nil {
		t.Fatal(err)
	}
	return guardWithToken(h, warmCommonsToken)
}

func authCall(t *testing.T, h http.Handler, method, path, body string, want int) string {
	t.Helper()
	req := httptest.NewRequest(method, path, bytes.NewBufferString(body))
	req.Header.Set("Authorization", "Bearer "+warmCommonsToken)
	if method == http.MethodPost {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != want {
		t.Fatalf("%s %s %s: got %d, want %d: %s", method, path, body, rec.Code, want, rec.Body)
	}
	return rec.Body.String()
}

func authJSON(t *testing.T, h http.Handler, path, body string, want int) map[string]any {
	t.Helper()
	var out map[string]any
	if raw := authCall(t, h, http.MethodPost, path, body, want); want == http.StatusOK {
		if err := json.Unmarshal([]byte(raw), &out); err != nil {
			t.Fatalf("%s: %v: %s", path, err, raw)
		}
	}
	return out
}

func stateOf(t *testing.T, h http.Handler) map[string]any {
	t.Helper()
	var st map[string]any
	if err := json.Unmarshal([]byte(authCall(t, h, http.MethodGet, "/api/state", "", 200)), &st); err != nil {
		t.Fatal(err)
	}
	return st
}

func balanceOf(t *testing.T, h http.Handler, name string) float64 {
	t.Helper()
	b, _ := stateOf(t, h)["exchange_balances"].(map[string]any)
	v, _ := b[name].(float64)
	return v
}

// 十二条新路由：没有口令一律 403，方法不对一律 405（同源/JSON 规则沿用 onlyMethods）。
var warmCommonsRoutes = []struct{ method, path string }{
	{"POST", "/api/exchange/list"}, {"POST", "/api/exchange/order"}, {"POST", "/api/exchange/accept"},
	{"POST", "/api/exchange/confirm"}, {"POST", "/api/exchange/groupbuy"},
	{"POST", "/api/why/ask"}, {"GET", "/api/why/trace?id=x"},
	{"POST", "/api/dm/retract"}, {"POST", "/api/guild/msg/send"}, {"GET", "/api/guild/msg/read?id=x"}, {"POST", "/api/guild/leave"},
}

func TestWarmCommonsRoutesNeedTokenAndRightMethod(t *testing.T) {
	h := commonsApp(t, t.TempDir())
	for _, rt := range warmCommonsRoutes {
		req := httptest.NewRequest(rt.method, rt.path, bytes.NewBufferString(`{}`))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Errorf("%s %s without token: %d, want 403", rt.method, rt.path, rec.Code)
		}
		req = httptest.NewRequest(rt.method, rt.path, bytes.NewBufferString(`{}`))
		req.Header.Set("Authorization", "Bearer wrong-token-wrong-token")
		req.Header.Set("Content-Type", "application/json")
		rec = httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Errorf("%s %s with wrong token: %d, want 403", rt.method, rt.path, rec.Code)
		}
		wrong := http.MethodGet
		if rt.method == http.MethodGet {
			wrong = http.MethodPost
		}
		path := strings.SplitN(rt.path, "?", 2)[0]
		authCall(t, h, wrong, path, `{}`, http.StatusMethodNotAllowed)
	}
	// 带口令但跨站来源的写入也不行。
	req := httptest.NewRequest("POST", "/api/exchange/list", bytes.NewBufferString(`{}`))
	req.Header.Set("Authorization", "Bearer "+warmCommonsToken)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", "http://evil.example")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Errorf("cross-origin write: %d, want 403", rec.Code)
	}
}

const soupListing = `{"title":"社区厨房热汤","unit_credits":10,"courier_credits":3,"min_safe_minutes":25,"group_buy_min":3,"group_discount":0.2,"stock":10}`

func TestWarmExchangeE2EEscrowConfirmAndRestart(t *testing.T) {
	dir := t.TempDir()
	h := commonsApp(t, dir)
	st := stateOf(t, h)
	if note, _ := st["exchange_note"].(string); !strings.Contains(note, "不是真钱") {
		t.Fatalf("state must say Care Credits are not real money: %q", note)
	}
	listing := authJSON(t, h, "/api/exchange/list", soupListing, 200)
	lid, _ := listing["id"].(string)
	if lid == "" || listing["maker_id"] != "我" {
		t.Fatalf("listing: %v", listing)
	}
	authJSON(t, h, "/api/exchange/list", soupListing, http.StatusConflict) // 同标题不能顶掉旧的

	ord := authJSON(t, h, "/api/exchange/order", `{"requester":"邻居甲","listing_id":"`+lid+`","minutes":30}`, 200)
	oid, _ := ord["id"].(string)
	if oid == "" || ord["status"] != "escrowed" || ord["maker_escrow"] != float64(10) {
		t.Fatalf("order: %v", ord)
	}
	if got := balanceOf(t, h, "邻居甲"); got != 37 { // 起步 50 − 10 − 3
		t.Fatalf("requester balance %.2f, want 37", got)
	}
	// 越权与坏输入：每一条都要被拒，并且账不动。
	authJSON(t, h, "/api/exchange/confirm", `{"order_id":"`+oid+`","confirmer":"邻居甲"}`, http.StatusConflict) // 还没到运输中：409
	authJSON(t, h, "/api/exchange/order", `{"requester":"邻居乙","listing_id":"`+lid+`","minutes":10}`, 400)    // 低于安全时限
	authJSON(t, h, "/api/exchange/order", `{"requester":"我","listing_id":"`+lid+`","minutes":30}`, 400)      // 摊主不能给自己下单
	authJSON(t, h, "/api/exchange/order", `{"requester":"  ","listing_id":"`+lid+`","minutes":30}`, 400)
	authJSON(t, h, "/api/exchange/order", `{"requester":"邻居乙","listing_id":"nope","minutes":30}`, http.StatusConflict)
	authJSON(t, h, "/api/exchange/accept", `{"order_id":"`+oid+`","courier":"邻居甲"}`, 400) // 骑手不能是下单人本人
	authJSON(t, h, "/api/exchange/accept", `{"order_id":"`+oid+`","courier":"骑手乙"}`, 200)
	for _, who := range []string{"骑手乙", "我", "路人"} { // 只有收件人能确认
		authJSON(t, h, "/api/exchange/confirm", `{"order_id":"`+oid+`","confirmer":"`+who+`"}`, http.StatusForbidden)
	}
	if balanceOf(t, h, "我") != 0 || balanceOf(t, h, "骑手乙") != 0 {
		t.Fatal("a rejected confirmation paid someone")
	}
	authJSON(t, h, "/api/exchange/confirm", `{"order_id":"`+oid+`","confirmer":"邻居甲"}`, 200)
	authJSON(t, h, "/api/exchange/confirm", `{"order_id":"`+oid+`","confirmer":"邻居甲"}`, http.StatusConflict) // 不能重复放款
	if balanceOf(t, h, "我") != 10 || balanceOf(t, h, "骑手乙") != 3 || balanceOf(t, h, "邻居甲") != 37 {
		t.Fatalf("zero-cut split wrong: %v", stateOf(t, h)["exchange_balances"])
	}

	// 重启：挂牌、订单、账都在（落盘到新文件 exchange.json）。
	h2 := commonsApp(t, dir)
	st = stateOf(t, h2)
	orders, _ := st["exchange_orders"].([]any)
	if ls, _ := st["exchange_listings"].([]any); len(ls) != 1 || len(orders) != 1 || orders[0].(map[string]any)["status"] != "delivered" {
		t.Fatalf("exchange did not survive restart: %v", st)
	}
	if balanceOf(t, h2, "我") != 10 || balanceOf(t, h2, "骑手乙") != 3 {
		t.Fatal("balances lost on restart")
	}
}

func TestWarmExchangeRejectsBadListings(t *testing.T) {
	h := commonsApp(t, t.TempDir())
	for name, body := range map[string]string{
		"空标题":   `{"title":" ","unit_credits":1,"min_safe_minutes":10,"stock":1}`,
		"安全时限低": `{"title":"x","unit_credits":1,"min_safe_minutes":4,"stock":1}`,
		"负快递费":  `{"title":"x","unit_credits":1,"courier_credits":-3,"min_safe_minutes":10,"stock":1}`,
		"零价格":   `{"title":"x","unit_credits":0,"min_safe_minutes":10,"stock":1}`,
		"零库存":   `{"title":"x","unit_credits":1,"min_safe_minutes":10,"stock":0}`,
		"库存过大":  `{"title":"x","unit_credits":1,"min_safe_minutes":10,"stock":100000}`,
		"折扣过大":  `{"title":"x","unit_credits":1,"min_safe_minutes":10,"stock":1,"group_discount":0.95,"group_buy_min":2}`,
		"一人拼团":  `{"title":"x","unit_credits":1,"min_safe_minutes":10,"stock":1,"group_buy_min":1}`,
		"坏JSON": `{`,
	} {
		if got := authCall(t, h, "POST", "/api/exchange/list", body, 400); got == "" {
			t.Errorf("%s: empty error body", name)
		}
	}
	if ls, _ := stateOf(t, h)["exchange_listings"].([]any); len(ls) != 0 {
		t.Fatal("a rejected listing was stored")
	}
}

func TestWarmExchangeGroupBuyE2E(t *testing.T) {
	dir := t.TempDir()
	h := commonsApp(t, dir)
	lid := authJSON(t, h, "/api/exchange/list", soupListing, 200)["id"].(string)
	join := func(who string, want int) map[string]any {
		return authJSON(t, h, "/api/exchange/groupbuy", `{"requester":"`+who+`","listing_id":"`+lid+`","minutes":30}`, want)
	}
	if r := join("甲", 200); r["triggered"] != false {
		t.Fatalf("first join triggered: %v", r)
	}
	join("甲", http.StatusConflict) // 同一个人不能自己凑满一团
	join("我", 400)                 // 摊主不能给自己拼单
	h = commonsApp(t, dir)         // 等待中的团重启后还在
	if r := join("乙", 200); r["triggered"] != false {
		t.Fatalf("second join triggered: %v", r)
	}
	r := join("丙", 200)
	orders, _ := r["orders"].([]any)
	if r["triggered"] != true || len(orders) != 3 || orders[0].(map[string]any)["maker_escrow"] != float64(8) {
		t.Fatalf("group of three should fire with the 20%% discount: %v", r)
	}
	if balanceOf(t, h, "甲") != 39 { // 50 − 8 − 3
		t.Fatalf("group member balance %.2f, want 39", balanceOf(t, h, "甲"))
	}
}

func TestWarmWhyTreeE2EPersistsAndTraces(t *testing.T) {
	dir := t.TempDir()
	h := commonsApp(t, dir)
	root := authJSON(t, h, "/api/why/ask", `{"question":"为什么孤独？","answer":"信息流只抢注意力","how_to_improve":"改成互助","falsifier":"孤独感没降"}`, 200)
	rid, _ := root["id"].(string)
	if rid == "" || root["depth"] != float64(0) || root["author_id"] != "我" {
		t.Fatalf("root: %v", root)
	}
	child := authJSON(t, h, "/api/why/ask", `{"parent_id":"`+rid+`","question":"为什么抢注意力？","answer":"广告按停留时间收费","falsifier":"零抽成站撑不住","author":"AI搭档"}`, 200)
	cid, _ := child["id"].(string)
	if child["depth"] != float64(1) || child["author_id"] != "AI搭档" {
		t.Fatalf("child: %v", child)
	}
	h = commonsApp(t, dir) // 重启后树还在
	var tr struct {
		Chain []core.WhyNode `json:"chain"`
		Depth int            `json:"depth"`
	}
	if err := json.Unmarshal([]byte(authCall(t, h, "GET", "/api/why/trace?id="+cid, "", 200)), &tr); err != nil || tr.Depth != 2 || tr.Chain[0].ID != cid || tr.Chain[1].ID != rid {
		t.Fatalf("trace after restart: %+v err=%v", tr, err)
	}
	if n := stateOf(t, h)["why_nodes"]; n != float64(2) {
		t.Fatalf("why_nodes=%v", n)
	}
	// 反向：缺证伪条件、父不存在、整句重复、超长、署名带控制字符、追不存在的号。
	authJSON(t, h, "/api/why/ask", `{"question":"q","answer":"a"}`, 400)
	authJSON(t, h, "/api/why/ask", `{"parent_id":"nope","question":"q","answer":"a","falsifier":"f"}`, 404)
	authJSON(t, h, "/api/why/ask", `{"question":"为什么孤独？","answer":"信息流只抢注意力","falsifier":"别的"}`, http.StatusConflict)
	authJSON(t, h, "/api/why/ask", `{"question":"`+strings.Repeat("问", 2001)+`","answer":"a","falsifier":"f"}`, http.StatusRequestEntityTooLarge)
	authJSON(t, h, "/api/why/ask", `{"question":"q","answer":"a","falsifier":"f","author":"a\u0007b"}`, 400)
	authCall(t, h, "GET", "/api/why/trace?id=nope", "", http.StatusNotFound)
	if tree, _ := stateOf(t, h)["why_nodes"].(float64); tree != 2 {
		t.Fatalf("rejected asks changed the tree: %v", tree)
	}
}

func TestWarmWhyTreeDepthCapAndCorruptFile(t *testing.T) {
	dir := t.TempDir()
	h := commonsApp(t, dir)
	parent := ""
	var last string
	for i := 0; i <= maxWhyDepth; i++ { // 深度 0..64 都允许
		body, _ := json.Marshal(map[string]string{"parent_id": parent, "question": "q" + strings.Repeat("x", i), "answer": "a", "falsifier": "f"})
		last = authJSON(t, h, "/api/why/ask", string(body), 200)["id"].(string)
		parent = last
	}
	body, _ := json.Marshal(map[string]string{"parent_id": parent, "question": "too deep", "answer": "a", "falsifier": "f"})
	authJSON(t, h, "/api/why/ask", string(body), 400)
	// 被改成环的文件：读盘时当作损坏隔离，不让追溯无限转。
	dir2 := t.TempDir()
	cyc := `{"Nodes":{"a":{"id":"a","parent_id":"b","depth":1,"question":"q","answer":"a","falsifier":"f","author_id":"x"},"b":{"id":"b","parent_id":"a","depth":1,"question":"q","answer":"a","falsifier":"f","author_id":"x"}}}`
	if err := core.AtomicWriteFile(dir2+"/"+whyTreeFile, []byte(cyc), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := newWarmHumanAppHandler(dir2); err == nil {
		t.Fatal("cyclic why-tree file must be rejected as corrupt")
	}
}

func TestWarmDMRetractE2EAndOnlySenderMayRetract(t *testing.T) {
	h := commonsApp(t, t.TempDir())
	id := authJSON(t, h, "/api/dm/send", `{"text":"想撤回的话","burn":false}`, 200)["id"].(string)
	if !strings.Contains(authCall(t, h, "POST", "/api/dm/read?id="+id, "", 200), "想撤回的话") {
		t.Fatal("message unreadable before retract")
	}
	authJSON(t, h, "/api/dm/retract", `{"id":"nope"}`, http.StatusNotFound)
	authJSON(t, h, "/api/dm/retract", `{}`, 400)
	authJSON(t, h, "/api/dm/retract", `{"id":"`+id+`"}`, 200)
	authCall(t, h, "POST", "/api/dm/read?id="+id, "", http.StatusGone) // 撤回后密文已抹零
	dms, _ := stateOf(t, h)["dm_messages"].([]any)
	if len(dms) != 1 || dms[0].(map[string]any)["retracted"] != true {
		t.Fatalf("state must show the retracted message: %v", dms)
	}

	// 越权反向：对方（挚友）发的消息，本机用户撤不了；消息原样还在。
	dm, err := core.NewDirectChannel("我", "挚友")
	if err != nil {
		t.Fatal(err)
	}
	theirs, err := dm.Send("挚友", []byte("对方的话"))
	if err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	mux := http.NewServeMux()
	registerWarmDMRoutes(mux, &mu, dm)
	g := guardWithToken(onlyMethods(mux, warmMethods), warmCommonsToken)
	authCall(t, g, "POST", "/api/dm/retract", `{"id":"`+theirs.ID+`"}`, http.StatusForbidden)
	if theirs.Retracted || len(theirs.Ciphertext) == 0 {
		t.Fatal("a non-sender retraction wiped the other person's message")
	}
	if plain, err := dm.ReadAt(theirs, 0); err != nil || string(plain) != "对方的话" {
		t.Fatalf("message damaged: %q %v", plain, err)
	}
}

func TestWarmGuildChatE2ELeaveRotatesKey(t *testing.T) {
	h := commonsApp(t, t.TempDir())
	st := stateOf(t, h)
	if st["guild_epoch"] != float64(1) || st["guild_joined"] != true {
		t.Fatalf("initial guild state: epoch=%v joined=%v", st["guild_epoch"], st["guild_joined"])
	}
	sent := authJSON(t, h, "/api/guild/msg/send", `{"text":"大家好，一起整理证据"}`, 200)
	mid := sent["id"].(string)
	var read map[string]any
	if err := json.Unmarshal([]byte(authCall(t, h, "GET", "/api/guild/msg/read?id="+mid, "", 200)), &read); err != nil || read["plaintext"] != "大家好，一起整理证据" || read["sender"] != "我" {
		t.Fatalf("read: %v %v", read, err)
	}
	authCall(t, h, "GET", "/api/guild/msg/read?id=nope", "", http.StatusNotFound)
	authJSON(t, h, "/api/guild/msg/send", `{"text":"  "}`, 400)
	authJSON(t, h, "/api/guild/msg/send", `{"text":"`+strings.Repeat("字", 2001)+`"}`, http.StatusRequestEntityTooLarge)
	authJSON(t, h, "/api/guild/leave", `{"member_id":"同行者"}`, http.StatusForbidden) // 不能替别人退出
	if stateOf(t, h)["guild_epoch"] != float64(1) {
		t.Fatal("a refused leave rotated the key")
	}
	left := authJSON(t, h, "/api/guild/leave", `{}`, 200)
	if left["epoch"] != float64(2) {
		t.Fatalf("leaving must advance the key epoch: %v", left)
	}
	st = stateOf(t, h)
	if st["guild_epoch"] != float64(2) || st["guild_joined"] != false {
		t.Fatalf("state after leave: %v %v", st["guild_epoch"], st["guild_joined"])
	}
	authCall(t, h, "GET", "/api/guild/msg/read?id="+mid, "", http.StatusForbidden) // 退出后旧消息也读不了
	authJSON(t, h, "/api/guild/msg/send", `{"text":"我还想说"}`, http.StatusForbidden)
	authJSON(t, h, "/api/guild/leave", `{}`, http.StatusConflict)
}

// 退出之后别的成员发的新消息，退出的人读不了；留下的成员照常读。
func TestWarmGuildLeaverCannotReadNewMessages(t *testing.T) {
	circle, err := core.NewGroupCircle("t", []string{"我", "同行者"})
	if err != nil {
		t.Fatal(err)
	}
	before, _ := circle.SendGroupMessage("同行者", []byte("退出前"))
	var mu sync.Mutex
	mux := http.NewServeMux()
	registerWarmGuildChatRoutes(mux, &mu, func() *core.GroupCircle { return circle })
	g := guardWithToken(onlyMethods(mux, warmMethods), warmCommonsToken)
	if !strings.Contains(authCall(t, g, "GET", "/api/guild/msg/read?id="+before.ID, "", 200), "退出前") {
		t.Fatal("member could not read an old message")
	}
	authCall(t, g, "POST", "/api/guild/leave", `{}`, 200)
	after, err := circle.SendGroupMessage("同行者", []byte("退出后的新消息"))
	if err != nil || after.Epoch != 2 || before.Epoch != 1 {
		t.Fatalf("remaining member must switch to the new epoch key: %v %d %d", err, after.Epoch, before.Epoch)
	}
	body := authCall(t, g, "GET", "/api/guild/msg/read?id="+after.ID, "", http.StatusForbidden)
	if strings.Contains(body, "退出后的新消息") {
		t.Fatal("plaintext leaked to the leaver")
	}
	if _, err := circle.ReadGroupMessage("同行者", after); err != nil {
		t.Fatalf("remaining member lost access: %v", err)
	}
}

func TestWarmStateReportsStrangerSelfLoops(t *testing.T) {
	// 同 TestWarmHTTPEthicsAndVoluntaryPass 的路径：写→被看见→收到心→传下去，数字从 0 变 1。
	h := selfApp(t, t.TempDir(), &[]time.Time{time.Now()}[0])
	w, token := localWish(t, h)
	if warmState(t, h)["stranger_self_loops"] != float64(0) {
		t.Fatal("fresh node must report 0 loops")
	}
	peer := selfApp(t, t.TempDir(), &[]time.Time{time.Now()}[0])
	// A2PROD: self-help is forbidden, so peer receives w via sync, offers real help, and syncs back before h confirms.
	hState := warmRequest(t, h, "POST", "/p2p/sync", "{}", 200)
	warmRequest(t, peer, "POST", "/p2p/sync", hState, 200)
	localPost(t, peer, "/api/offer", "", map[string]string{"wish_id": w.ID, "message": "here"}, 200)
	peerState := warmRequest(t, peer, "POST", "/p2p/sync", "{}", 200)
	warmRequest(t, h, "POST", "/p2p/sync", peerState, 200)
	localPost(t, h, "/api/confirm", token, map[string]string{"wish_id": w.ID, "gratitude": "thanks"}, 200)
	// PassOn must go to a third stranger (not back to the direct giver peer).
	peer2 := selfApp(t, t.TempDir(), &[]time.Time{time.Now()}[0])
	dst, _ := localWish(t, peer2)
	peer2State := warmRequest(t, peer2, "POST", "/p2p/sync", "{}", 200)
	warmRequest(t, h, "POST", "/p2p/sync", peer2State, 200)
	if warmState(t, h)["stranger_self_loops"] != float64(0) {
		t.Fatal("confirmed but not yet passed on must still be 0")
	}
	localPost(t, h, "/api/offer", token, map[string]string{"wish_id": dst.ID, "source": w.ID, "message": "onward"}, 200)
	if got := warmState(t, h)["stranger_self_loops"]; got != float64(1) {
		t.Fatalf("stranger_self_loops=%v, want 1", got)
	}
}
