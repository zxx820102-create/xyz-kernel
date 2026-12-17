package kernel

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"
)

// A2CODE 第 5 件：愿多到整份快照越过 4 MiB 后，同步也要能完成，且单个请求/响应都 ≤ 1 MiB。

// seedCareWishes 直接往节点状态里放 n 条已过校验的愿（不逐条写盘，只在最后写一次）。
func seedCareWishes(t *testing.T, node *P2PCareNode, count int, text string) {
	t.Helper()
	node.mu.Lock()
	defer node.mu.Unlock()
	for i := 0; i < count; i++ {
		id := fmt.Sprintf("%s%06d", node.state.NodeID[:8], i)
		node.state.Wishes[id] = CareWish{ID: id, AuthorID: node.state.NodeID, AuthorName: node.state.DisplayName,
			Text: fmt.Sprintf("%s%06d", text, i), CreatedAt: int64(1000 + i), Status: "open", Clock: 1}
	}
	if err := node.persistLocked(); err != nil {
		t.Fatal(err)
	}
}

type sizeProbe struct {
	mu              sync.Mutex
	maxReq, maxResp int
	perPath         map[string]int
}

func (p *sizeProbe) wrap(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		r.Body = io.NopCloser(bytes.NewReader(body))
		rec := httptest.NewRecorder()
		next.ServeHTTP(rec, r)
		p.mu.Lock()
		if len(body) > p.maxReq {
			p.maxReq = len(body)
		}
		if rec.Body.Len() > p.maxResp {
			p.maxResp = rec.Body.Len()
		}
		if p.perPath == nil {
			p.perPath = map[string]int{}
		}
		p.perPath[r.URL.Path]++
		p.mu.Unlock()
		for k, v := range rec.Header() {
			w.Header()[k] = v
		}
		w.WriteHeader(rec.Code)
		_, _ = w.Write(rec.Body.Bytes())
	})
}

func careMux(n *P2PCareNode, withDelta bool) *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("/p2p/sync", n.SyncHandler)
	if withDelta {
		mux.HandleFunc(SyncBucketsPath, n.SyncBucketsHandler)
		mux.HandleFunc(SyncIndexPath, n.SyncIndexHandler)
		mux.HandleFunc(SyncPullPath, n.SyncPullHandler)
		mux.HandleFunc(SyncPushPath, n.SyncPushHandler)
	}
	return mux
}

func runDeltaScale(t *testing.T, count int) {
	if testing.Short() {
		t.Skip("-short：大状态同步跳过")
	}
	text := strings.Repeat("愿", 480) // 单条在 500 字线以内，过得了同伴校验；3000 条时整份快照 > 4 MiB
	a, b := openCare(t, "甲"), openCare(t, "乙")
	seedCareWishes(t, a, count, text)
	seedCareWishes(t, b, 50, "乙的"+text)
	snap, _ := a.Snapshot()
	full := 0
	for _, w := range snap.Wishes {
		full += len(w.Text) + 200
	}
	var pa, pb sizeProbe
	srvA := httptest.NewServer(pa.wrap(careMux(a, true)))
	defer srvA.Close()
	srvB := httptest.NewServer(pb.wrap(careMux(b, true)))
	defer srvB.Close()
	t.Logf("A2CODE 甲有 %d 条，整份快照约 %.2f MB", count, float64(full)/1e6)
	for round := 0; round < 3; round++ {
		if _, err := b.SyncWithPeer(srvA.URL); err != nil {
			t.Fatalf("第 %d 轮 乙→甲 同步失败：%v", round, err)
		}
	}
	_, la := a.Snapshot()
	_, lb := b.Snapshot()
	t.Logf("A2CODE 同步后 甲=%d 乙=%d；甲端最大请求 %d B，最大响应 %d B；乙端最大请求 %d B，最大响应 %d B", len(la), len(lb), pa.maxReq, pa.maxResp, pb.maxReq, pb.maxResp)
	if len(la) != count+50 || len(lb) != count+50 {
		t.Fatalf("两边条数应都是 %d：甲=%d 乙=%d", count+50, len(la), len(lb))
	}
	for _, m := range []int{pa.maxReq, pa.maxResp, pb.maxReq, pb.maxResp} {
		if m > 1<<20 {
			t.Errorf("单个请求/响应应 ≤ 1 MiB，实得 %d", m)
		}
	}
	// 方向反过来：有大状态的一方作客户端，把整份推给一个空节点（推送页同样 ≤ 1 MiB）
	c := openCare(t, "丙")
	var pc sizeProbe
	srvC := httptest.NewServer(pc.wrap(careMux(c, true)))
	defer srvC.Close()
	if _, err := a.SyncWithPeer(srvC.URL); err != nil {
		t.Fatalf("甲→丙 推送失败：%v", err)
	}
	_, lc := c.Snapshot()
	t.Logf("A2CODE 甲→丙 推送后 丙=%d；丙端最大请求 %d B，最大响应 %d B", len(lc), pc.maxReq, pc.maxResp)
	if len(lc) != count+50 {
		t.Fatalf("丙应收到 %d 条，得 %d", count+50, len(lc))
	}
	if pc.maxReq > 1<<20 || pc.maxResp > 1<<20 {
		t.Errorf("推送页应 ≤ 1 MiB：请求 %d 响应 %d", pc.maxReq, pc.maxResp)
	}
	// 已经一致：再同步一次只交换桶摘要，不发 index/pull/push
	pa.perPath = nil
	if c, err := b.SyncWithPeer(srvA.URL); err != nil || c != 0 {
		t.Fatalf("已一致时再同步：changed=%d err=%v", c, err)
	}
	if pa.perPath[SyncIndexPath]+pa.perPath[SyncPullPath]+pa.perPath[SyncPushPath] != 0 {
		t.Errorf("已一致时不该再有 index/pull/push：%v", pa.perPath)
	}
}

func TestA2CodeDeltaSyncPast4MiB3000(t *testing.T) { runDeltaScale(t, 3000) }
func TestA2CodeDeltaSyncPast4MiB5000(t *testing.T) { runDeltaScale(t, 5000) }

// 4 MiB 的整份上限一字未动：老路径在状态超过 4 MiB 后仍是 400（只是新路径不再走它）。
func TestA2CodeLegacyFullSyncStillCapped(t *testing.T) {
	if testing.Short() {
		t.Skip("-short")
	}
	a, b := openCare(t, "甲"), openCare(t, "乙")
	seedCareWishes(t, a, 3000, strings.Repeat("愿", 480))
	srv := httptest.NewServer(careMux(b, false))
	defer srv.Close()
	if _, err := a.syncWithPeerFull(srv.URL); err == nil || !strings.Contains(err.Error(), "400") {
		t.Fatalf("整份同步超过 4 MiB 应仍报 400：%v", err)
	}
}

// 老同伴（没有差量接口）：自动退回整份同步，行为不变。
func TestA2CodeDeltaFallsBackToFullForOldPeer(t *testing.T) {
	a, b := openCare(t, "甲"), openCare(t, "乙")
	if _, err := a.PostWish("甲", "老同伴也要能同步的一句愿"); err != nil {
		t.Fatal(err)
	}
	var pb sizeProbe
	srv := httptest.NewServer(pb.wrap(careMux(b, false)))
	defer srv.Close()
	if _, err := a.SyncWithPeer(srv.URL); err != nil {
		t.Fatal(err)
	}
	if _, got := b.Snapshot(); len(got) != 1 {
		t.Errorf("退回整份同步后对端应收到 1 条，得 %d", len(got))
	}
	if pb.perPath["/p2p/sync"] != 1 {
		t.Errorf("应走一次整份同步：%v", pb.perPath)
	}
}

func TestA2CodeDeltaServerRefusesOversizedAndBadInput(t *testing.T) {
	n := openCare(t, "乙")
	ids := make([]string, syncPullMaxIDs+1)
	for i := range ids {
		ids[i] = fmt.Sprint(i)
	}
	rr := httptest.NewRecorder()
	body := `{"ids":["` + strings.Join(ids, `","`) + `"]}`
	n.SyncPullHandler(rr, httptest.NewRequest(http.MethodPost, SyncPullPath, strings.NewReader(body)))
	if rr.Code != http.StatusRequestEntityTooLarge {
		t.Errorf("一次要太多 ID 应回 413，得 %d", rr.Code)
	}
	// 推来的愿照旧过同一道门：Clock 超窗口的整条拒收
	push := `{"wishes":{"zz":{"id":"zz","author_id":"p","author_name":"p","text":"愿","status":"open","clock":4611686018427387904}}}`
	rr = httptest.NewRecorder()
	n.SyncPushHandler(rr, httptest.NewRequest(http.MethodPost, SyncPushPath, strings.NewReader(push)))
	if _, list := n.Snapshot(); rr.Code != 200 || len(list) != 0 {
		t.Errorf("Clock 超窗口的愿应被拒：code=%d 愿数=%d", rr.Code, len(list))
	}
}

// 只记数不断言：5000 条（约 8 MB 状态）时单条写盘延迟的中位数。存盘仍是整份重写（改成追加日志要迁移
// 用户已有的 care_node_state.json，归维护者定），所以这里只量，不设门。
func TestA2CodeReportWriteLatency5000(t *testing.T) {
	if testing.Short() {
		t.Skip("-short")
	}
	n := openCare(t, "甲")
	seedCareWishes(t, n, 5000, strings.Repeat("愿", 480))
	var ds []time.Duration
	for i := 0; i < 15; i++ {
		st := time.Now()
		if _, err := n.PostWish("甲", fmt.Sprintf("延迟探针%d", i)); err != nil {
			t.Fatal(err)
		}
		ds = append(ds, time.Since(st))
	}
	sort.Slice(ds, func(i, j int) bool { return ds[i] < ds[j] })
	t.Logf("A2CODE 5000 条时单条写盘 p50=%v max=%v", ds[len(ds)/2], ds[len(ds)-1])
}
