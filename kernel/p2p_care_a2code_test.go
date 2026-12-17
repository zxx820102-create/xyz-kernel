package kernel

import (
	"crypto/ed25519"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// A2CODE 第 3 件：同伴同步不收没签名的"已确认"、不合并同伴报的积分和温暖指数、
// 时钟不许跳过窗口、写盘失败回滚并报错。

func openCare(t *testing.T, name string) *P2PCareNode {
	t.Helper()
	n, err := OpenP2PCareNode(t.TempDir(), name)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func confirmedCount(n *P2PCareNode) int {
	_, list := n.Snapshot()
	c := 0
	for _, w := range list {
		if w.Status == "confirmed" {
			c++
		}
	}
	return c
}

func TestA2CodePeerForgedConfirmedCreditsClockRejected(t *testing.T) {
	n := openCare(t, "我")
	remote := CareNodeState{
		NodeID: "eeeeeeeeeeeeeeee",
		Wishes: map[string]CareWish{
			"f00df00df00df00d": {ID: "f00df00df00df00d", AuthorID: "eeeeeeeeeeeeeeee", AuthorName: "路人", Text: "希望有人陪我说说话",
				Status: "confirmed", OfferBy: "x", FulfilledBy: "x", HelperName: "某人", ReceiptID: "0000000000000000", Clock: 1 << 62},
			"f00df00df00df00e": {ID: "f00df00df00df00e", AuthorID: "eeeeeeeeeeeeeeee", AuthorName: "路人", Text: "希望有人陪我说说话二",
				Status: "confirmed", OfferBy: "x", OfferName: "某人", FulfilledBy: "x", HelperName: "某人", ReceiptID: "0000000000000000", Clock: 3},
		},
		TimebankCredits: map[string]float64{"我": 1e12, "某人": 1e12},
		LoveIndex:       1e15,
	}
	changed, _, err := n.MergeRemoteStateErr(remote)
	if err != nil {
		t.Fatal(err)
	}
	snap, list := n.Snapshot()
	t.Logf("A2CODE changed=%d confirmed=%d credits[我]=%g love=%g 愿数=%d", changed, confirmedCount(n), snap.TimebankCredits["我"], snap.LoveIndex, len(list))
	if confirmedCount(n) != 0 {
		t.Errorf("无签名的已确认不该计入：%d", confirmedCount(n))
	}
	if snap.TimebankCredits["我"] != 0 || snap.TimebankCredits["某人"] != 0 {
		t.Errorf("同伴报的积分不该并入：%v", snap.TimebankCredits)
	}
	if snap.LoveIndex != 100.0 {
		t.Errorf("同伴报的温暖指数不该并入：%g", snap.LoveIndex)
	}
	if _, ok := snap.Wishes["f00df00df00df00d"]; ok {
		t.Errorf("Clock=2^62 的愿应整条拒收")
	}
	if w, ok := snap.Wishes["f00df00df00df00e"]; !ok || w.Status != "offered" || w.ReceiptID != "" || w.FulfilledBy != "" {
		t.Errorf("核不过的已确认应降级为 offered 并清掉回执：%+v", w)
	}
}

func TestA2CodeClockWindowForExistingWish(t *testing.T) {
	n := openCare(t, "我")
	base := CareWish{ID: "a1a1a1a1a1a1a1a1", AuthorID: "pppppppp", AuthorName: "朋友", Text: "希望明天顺利", Status: "open", Clock: 1}
	if c, _, err := n.MergeRemoteStateErr(CareNodeState{Wishes: map[string]CareWish{base.ID: base}}); err != nil || c != 1 {
		t.Fatalf("首次收下失败：c=%d err=%v", c, err)
	}
	jump := base
	jump.Status, jump.OfferBy, jump.OfferName, jump.Clock = "offered", "h", "H", 1+MaxPeerClockAhead+1
	if c, _, _ := n.MergeRemoteStateErr(CareNodeState{Wishes: map[string]CareWish{base.ID: jump}}); c != 0 {
		t.Errorf("时钟超窗口应拒收，changed=%d", c)
	}
	ok := base
	ok.Status, ok.OfferBy, ok.OfferName, ok.Clock = "offered", "h", "H", 1+MaxPeerClockAhead
	if c, _, _ := n.MergeRemoteStateErr(CareNodeState{Wishes: map[string]CareWish{base.ID: ok}}); c != 1 {
		t.Errorf("窗口以内应正常收下，changed=%d", c)
	}
}

// 两台新节点真实往返：A 许愿 → B 帮 → A 确认 → B 同步回来仍是"已确认"，
// 且 B 本机自己按核过的确认记一次积分和温暖指数（同步两次也只记一次）。
func TestA2CodeSignedConfirmationRoundTrip(t *testing.T) {
	a, b := openCare(t, "A"), openCare(t, "B")
	w, err := a.PostWish("A", "希望今晚睡个好觉")
	if err != nil {
		t.Fatal(err)
	}
	sync := func(from, to *P2PCareNode) {
		snap, _ := from.Snapshot()
		if _, _, err := to.MergeRemoteStateErr(snap); err != nil {
			t.Fatal(err)
		}
	}
	sync(a, b)
	if _, err := b.OfferHelp(w.ID, b.state.NodeID, "B", "我陪你"); err != nil {
		t.Fatal(err)
	}
	sync(b, a)
	if _, err := a.ConfirmCareReceived(w.ID, w.AuthorID, "谢谢你"); err != nil {
		t.Fatal(err)
	}
	sync(a, b)
	sync(a, b)
	if confirmedCount(a) != 1 || confirmedCount(b) != 1 {
		t.Fatalf("两边都应是已确认：A=%d B=%d", confirmedCount(a), confirmedCount(b))
	}
	sb, _ := b.Snapshot()
	t.Logf("A2CODE B 本机 credits[B]=%g love=%g", sb.TimebankCredits["B"], sb.LoveIndex)
	if sb.TimebankCredits[b.state.NodeID] != 1.0 {
		t.Errorf("B 应按核过的确认只记 1 次积分：%v", sb.TimebankCredits)
	}
	if sb.LoveIndex < 100.67 || sb.LoveIndex > 100.69 {
		t.Errorf("温暖指数应只涨一次 0.68：%g", sb.LoveIndex)
	}
}

func TestA2CodeTamperedConfirmationDowngraded(t *testing.T) {
	a, b := openCare(t, "A"), openCare(t, "B")
	w, _ := a.PostWish("A", "希望家里平安")
	snapA, _ := a.Snapshot()
	_, _, _ = b.MergeRemoteStateErr(snapA)
	_, _ = b.OfferHelp(w.ID, b.state.NodeID, "B", "我来")
	snapB, _ := b.Snapshot()
	_, _, _ = a.MergeRemoteStateErr(snapB)
	if _, err := a.ConfirmCareReceived(w.ID, w.AuthorID, "谢谢"); err != nil {
		t.Fatal(err)
	}
	good, _ := a.Snapshot()
	mutate := map[string]func(*CareWish){
		"改感谢语":     func(x *CareWish) { x.GratitudeNote = "谢谢（被改）" },
		"改帮助者":     func(x *CareWish) { x.OfferBy = "someone-else"; x.FulfilledBy = "someone-else" },
		"换作者公钥":    func(x *CareWish) { x.AuthorPub = strings.Repeat("ab", 32) },
		"去掉签名":     func(x *CareWish) { x.ReceiptSig = "" },
		"回执号与签名不符": func(x *CareWish) { x.ReceiptID = "0000000000000000" },
	}
	for name, f := range mutate {
		c := openCare(t, "C")
		snap := CareNodeState{NodeID: good.NodeID, Wishes: map[string]CareWish{}}
		for k, v := range good.Wishes {
			f(&v)
			snap.Wishes[k] = v
		}
		if _, _, err := c.MergeRemoteStateErr(snap); err != nil {
			t.Fatal(err)
		}
		if confirmedCount(c) != 0 {
			t.Errorf("%s：被改动的已确认不该被计入", name)
		}
		if cs, _ := c.Snapshot(); cs.LoveIndex != 100.0 || len(cs.TimebankCredits) != 0 {
			t.Errorf("%s：不该记积分/温暖指数 love=%g credits=%v", name, cs.LoveIndex, cs.TimebankCredits)
		}
	}
	// 对照：没改动的能被收下
	c := openCare(t, "C")
	_, _, _ = c.MergeRemoteStateErr(good)
	if confirmedCount(c) != 1 {
		t.Errorf("对照：原样的已确认应被收下")
	}
}

// 旧版本节点自己确认过的愿（没有 receipt_sig）：对外发送时本机补出同一份确定性签名，不改磁盘。
func TestA2CodeLegacyOwnConfirmationSignedOnTheWayOut(t *testing.T) {
	a, b := openCare(t, "A"), openCare(t, "B")
	w, _ := a.PostWish("A", "旧版本确认过的愿")
	snapA, _ := a.Snapshot()
	_, _, _ = b.MergeRemoteStateErr(snapA)
	_, _ = b.OfferHelp(w.ID, b.state.NodeID, "B", "来了")
	snapB, _ := b.Snapshot()
	_, _, _ = a.MergeRemoteStateErr(snapB)
	if _, err := a.ConfirmCareReceived(w.ID, w.AuthorID, "谢谢"); err != nil {
		t.Fatal(err)
	}
	// 模拟旧版本留下的记录：没有 author_pub / receipt_sig
	a.mu.Lock()
	lw := a.state.Wishes[w.ID]
	lw.AuthorPub, lw.ReceiptSig = "", ""
	lw.ReceiptID = hexOf(ed25519Sign(a.priv, careConfirmMsgV1(lw.ID, lw.OfferBy, lw.GratitudeNote))[:8]) // 旧版本的回执号是 v1 签名的前 8 字节
	a.state.Wishes[w.ID] = lw
	a.mu.Unlock()
	out, _ := a.Snapshot()
	if out.Wishes[w.ID].ReceiptSig == "" || out.Wishes[w.ID].AuthorPub == "" {
		t.Fatalf("对外快照应补出签名与公钥")
	}
	a.mu.RLock()
	stored := a.state.Wishes[w.ID]
	a.mu.RUnlock()
	if stored.ReceiptSig != "" {
		t.Errorf("补签只在对外快照里，不许改本机状态")
	}
	c := openCare(t, "C")
	_, _, _ = c.MergeRemoteStateErr(out)
	if confirmedCount(c) != 1 {
		t.Errorf("补签后的旧确认应被新节点收下")
	}
}

func TestA2CodeLocalConfirmedNotOverwrittenByPeer(t *testing.T) {
	a, b := openCare(t, "A"), openCare(t, "B")
	w, _ := a.PostWish("A", "希望一切顺利")
	snapA, _ := a.Snapshot()
	_, _, _ = b.MergeRemoteStateErr(snapA)
	_, _ = b.OfferHelp(w.ID, b.state.NodeID, "B", "来了")
	snapB, _ := b.Snapshot()
	_, _, _ = a.MergeRemoteStateErr(snapB)
	_, _ = a.ConfirmCareReceived(w.ID, w.AuthorID, "谢谢")
	snapA2, _ := a.Snapshot()
	_, _, _ = b.MergeRemoteStateErr(snapA2) // B 现在是已确认
	evil := snapA2.Wishes[w.ID]
	evil.Status, evil.ReceiptID, evil.ReceiptSig, evil.FulfilledBy, evil.Clock = "offered", "", "", "", evil.Clock+5
	if _, _, err := b.MergeRemoteStateErr(CareNodeState{Wishes: map[string]CareWish{w.ID: evil}}); err != nil {
		t.Fatal(err)
	}
	if confirmedCount(b) != 1 {
		t.Errorf("已确认是终态，同伴不能用更大的时钟把它改回去")
	}
}

func TestA2CodeMergePersistFailureRollsBackAndReports(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("需要能用权限位挡住写入的非 root 类 Unix 环境")
	}
	dir := filepath.Join(t.TempDir(), "node")
	n, err := OpenP2PCareNode(dir, "我")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(dir, 0o700)
	remote := CareNodeState{Wishes: map[string]CareWish{
		"a1a1a1a1a1a1a1a1": {ID: "a1a1a1a1a1a1a1a1", AuthorID: "eeeeeeeeeeeeeeee", AuthorName: "朋友", Text: "希望明天顺利", Status: "open", Clock: 1},
	}}
	changed, _, err := n.MergeRemoteStateErr(remote)
	if err == nil || !strings.HasPrefix(err.Error(), ErrCarePersist.Error()) {
		t.Fatalf("写盘失败应返回 %s，得 %v", ErrCarePersist.Error(), err)
	}
	if changed != 0 {
		t.Errorf("写盘失败时 changed 应为 0，得 %d", changed)
	}
	if _, list := n.Snapshot(); len(list) != 0 {
		t.Errorf("内存应回滚，不留幽灵愿：%d 条", len(list))
	}
	// 同一句话经 HTTP 同步入口：回 500
	body := strings.NewReader(`{"wishes":{"a1a1a1a1a1a1a1a1":{"id":"a1a1a1a1a1a1a1a1","author_id":"eeeeeeeeeeeeeeee","author_name":"朋友","text":"希望明天顺利","status":"open","clock":1}}}`)
	rr := httptest.NewRecorder()
	n.SyncHandler(rr, httptest.NewRequest(http.MethodPost, "/p2p/sync", body))
	if rr.Code != http.StatusInternalServerError {
		t.Errorf("SyncHandler 写盘失败应回 500，得 %d", rr.Code)
	}
	_ = os.Chmod(dir, 0o700)
	n2, err := OpenP2PCareNode(dir, "我")
	if err != nil {
		t.Fatal(err)
	}
	if _, after := n2.Snapshot(); len(after) != 0 {
		t.Errorf("重开后不该有幽灵愿：%d", len(after))
	}
}

// 积分记在谁名下，必须是作者签过名的：转发的同伴只改 HelperName，不许把积分记到任意名字上。
func TestA2CodeRelayCannotRedirectCreditByRenamingHelper(t *testing.T) {
	a, b := openCare(t, "A"), openCare(t, "B")
	w, _ := a.PostWish("A", "希望一切顺利")
	snapA, _ := a.Snapshot()
	_, _, _ = b.MergeRemoteStateErr(snapA)
	_, _ = b.OfferHelp(w.ID, b.state.NodeID, "B", "来了")
	snapB, _ := b.Snapshot()
	_, _, _ = a.MergeRemoteStateErr(snapB)
	if _, err := a.ConfirmCareReceived(w.ID, w.AuthorID, "谢谢"); err != nil {
		t.Fatal(err)
	}
	good, _ := a.Snapshot()
	forged := CareNodeState{NodeID: good.NodeID, Wishes: map[string]CareWish{}}
	for k, v := range good.Wishes {
		v.HelperName = "路人甲"
		forged.Wishes[k] = v
	}
	c := openCare(t, "C")
	if _, _, err := c.MergeRemoteStateErr(forged); err != nil {
		t.Fatal(err)
	}
	cs, _ := c.Snapshot()
	if cs.TimebankCredits["路人甲"] != 0 || confirmedCount(c) != 0 {
		t.Errorf("只改 HelperName 不该记积分也不该算已确认：credits=%v confirmed=%d", cs.TimebankCredits, confirmedCount(c))
	}
	// 对照：原样的确认记在签过名的 B 名下
	d := openCare(t, "D")
	_, _, _ = d.MergeRemoteStateErr(good)
	ds, _ := d.Snapshot()
	if ds.TimebankCredits[b.state.NodeID] != 1.0 {
		t.Errorf("原样确认应记在 B NodeID 名下：%v", ds.TimebankCredits)
	}
}

// 旧版本（v1，签名里没有 helper_name）确认过的愿：状态认，但不按名字记积分。
func TestA2CodeLegacyV1ConfirmationAcceptedWithoutCredit(t *testing.T) {
	a, b := openCare(t, "A"), openCare(t, "B")
	w, _ := a.PostWish("A", "旧版本确认过的愿")
	snapA, _ := a.Snapshot()
	_, _, _ = b.MergeRemoteStateErr(snapA)
	_, _ = b.OfferHelp(w.ID, b.state.NodeID, "B", "来了")
	snapB, _ := b.Snapshot()
	_, _, _ = a.MergeRemoteStateErr(snapB)
	_, _ = a.ConfirmCareReceived(w.ID, w.AuthorID, "谢谢")
	a.mu.Lock()
	lw := a.state.Wishes[w.ID]
	lw.AuthorPub, lw.ReceiptSig = "", ""
	sig := ed25519Sign(a.priv, careConfirmMsgV1(lw.ID, lw.OfferBy, lw.GratitudeNote))
	lw.ReceiptID = hexOf(sig[:8]) // 旧版本的回执号是 v1 签名的前 8 字节
	a.state.Wishes[w.ID] = lw
	a.mu.Unlock()
	out, _ := a.Snapshot()
	c := openCare(t, "C")
	_, _, _ = c.MergeRemoteStateErr(out)
	cs, _ := c.Snapshot()
	if confirmedCount(c) != 1 {
		t.Errorf("v1 签名的旧确认状态应被收下")
	}
	if len(cs.TimebankCredits) != 0 || cs.LoveIndex != 100.0 {
		t.Errorf("v1 确认不按名字记积分/温暖指数：%v %g", cs.TimebankCredits, cs.LoveIndex)
	}
}

// 伪造的高时钟"已确认"被降级后，不许永久挡住之后真的确认。
func TestA2CodeForgedHighClockCannotBlockRealConfirmation(t *testing.T) {
	a, b := openCare(t, "A"), openCare(t, "B")
	w, _ := a.PostWish("A", "希望今晚顺利")
	snapA, _ := a.Snapshot()
	_, _, _ = b.MergeRemoteStateErr(snapA)
	// M 发来同 ID 的伪确认，时钟在窗口内但很大
	fake := snapA.Wishes[w.ID]
	fake.Status, fake.OfferBy, fake.OfferName, fake.FulfilledBy, fake.HelperName = "confirmed", "m", "M", "m", "M"
	fake.ReceiptID, fake.Clock = "0000000000000000", 1000
	if _, _, err := b.MergeRemoteStateErr(CareNodeState{Wishes: map[string]CareWish{w.ID: fake}}); err != nil {
		t.Fatal(err)
	}
	if confirmedCount(b) != 0 {
		t.Fatalf("伪确认不该算数")
	}
	// A 收到 B 的帮助、真确认，再同步给 B
	_, _ = b.OfferHelp(w.ID, b.state.NodeID, "B", "来了")
	snapB, _ := b.Snapshot()
	_, _, _ = a.MergeRemoteStateErr(snapB)
	if _, err := a.ConfirmCareReceived(w.ID, w.AuthorID, "谢谢"); err != nil {
		t.Fatal(err)
	}
	real, _ := a.Snapshot()
	_, _, _ = b.MergeRemoteStateErr(real)
	if confirmedCount(b) != 1 {
		t.Errorf("真确认被之前伪造的高时钟挡住了")
	}
	bs, _ := b.Snapshot()
	if bs.TimebankCredits[b.state.NodeID] != 1.0 {
		t.Errorf("真确认应记 1 次积分：%v", bs.TimebankCredits)
	}
}

// 传心（PassedTo）只发生在已确认的愿上：用真实节点签过名的已确认愿，验证心不会被退回未花。
func TestA2CodePassedToSurvivesStaleSnapshotOnSignedConfirmation(t *testing.T) {
	a, b := openCare(t, "A"), openCare(t, "B")
	w, _ := a.PostWish("A", "希望一切顺利")
	snapA, _ := a.Snapshot()
	_, _, _ = b.MergeRemoteStateErr(snapA)
	_, _ = b.OfferHelp(w.ID, b.state.NodeID, "B", "来了")
	snapB, _ := b.Snapshot()
	_, _, _ = a.MergeRemoteStateErr(snapB)
	_, _ = a.ConfirmCareReceived(w.ID, w.AuthorID, "谢谢")
	stale, _ := a.Snapshot() // PassedTo 还是空的旧快照
	a.mu.Lock()
	lw := a.state.Wishes[w.ID]
	lw.PassedTo, lw.Clock = "next-wish", lw.Clock+1
	a.state.Wishes[w.ID] = lw
	a.mu.Unlock()
	fresh, _ := a.Snapshot()
	for _, order := range [][]CareNodeState{{stale, fresh}, {fresh, stale}} {
		c := openCare(t, "C")
		for _, s := range order {
			if _, _, err := c.MergeRemoteStateErr(s); err != nil {
				t.Fatal(err)
			}
		}
		cs, _ := c.Snapshot()
		got := cs.Wishes[w.ID]
		if got.PassedTo != "next-wish" || got.Status != "confirmed" || got.Clock != fresh.Wishes[w.ID].Clock {
			t.Errorf("心被退回未花或状态/时钟没跟上：%+v", got)
		}
	}
}

func ed25519Sign(priv []byte, msg []byte) []byte { return ed25519.Sign(ed25519.PrivateKey(priv), msg) }
func hexOf(b []byte) string                      { return hex.EncodeToString(b) }
