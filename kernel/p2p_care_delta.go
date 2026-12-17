package kernel

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sort"
	"time"
)

// 差量同步（A2CODE 第 5 件）：愿一多，整份快照会越过 /p2p/sync 的 4 MiB 上限，从此两边再也同步不上。
// 新协议只发"两边不一样"的愿，单个请求和响应都不超过 SyncPageBytes：
//  1. buckets：交换 256 个桶的摘要（每桶＝桶内每条愿的内容摘要排序后再哈希），摘要相同的桶整个跳过；
//  2. index：对不同的桶，交换 (愿 ID → 内容摘要)；
//  3. pull / push：按页取、按页推；每页最多 MaxSyncNewWishes 条、SyncPageBytes 字节，
//     推来的愿照旧经 MergeRemoteStateErr（同一道校验、签名核验、时钟窗口、写盘失败回滚）。
//
// 旧的整份 /p2p/sync 原样保留给老同伴；对端没有这些路径（404/405）时 SyncWithPeer 自动退回整份同步。
// 4 MiB 的上限一字未动。
const (
	SyncBucketsPath = "/p2p/sync2/buckets"
	SyncIndexPath   = "/p2p/sync2/index"
	SyncPullPath    = "/p2p/sync2/pull"
	SyncPushPath    = "/p2p/sync2/push"

	syncBucketCount   = 256
	SyncPageBytes     = 900 << 10 // 单页（请求体或响应体）的字节上限，留出 JSON 外壳后仍 ≤ 1 MiB
	syncIndexGroup    = 8         // 一次 index 请求最多问几个桶
	syncIndexMaxItems = 20000     // 一次 index 响应最多条数
	syncPullMaxIDs    = 500       // 一次 pull 请求最多要几个 ID（≈ 20 KiB，在 64 KiB 的写接口上限内）
)

// ErrDeltaUnsupported：对端没有差量同步接口（老版本），调用方应退回整份同步。
var ErrDeltaUnsupported = errors.New("peer has no delta sync")

func careBucketOf(id string) int {
	h := sha256.Sum256([]byte(id))
	return int(h[0])
}

// careWishDigest 是一条愿的内容摘要（对外视图，含补出的签名）：任何字段不同摘要就不同。
func careWishDigest(w CareWish) string {
	raw, _ := json.Marshal(w)
	h := sha256.Sum256(raw)
	return hex.EncodeToString(h[:8])
}

// deltaView 取本机所有愿的对外视图摘要：id → 摘要。
func (n *P2PCareNode) deltaView() map[string]string {
	n.mu.RLock()
	defer n.mu.RUnlock()
	out := make(map[string]string, len(n.state.Wishes))
	for id, w := range n.state.Wishes {
		out[id] = careWishDigest(n.signedForExport(w))
	}
	return out
}

func bucketDigests(view map[string]string) []string {
	per := make([][]string, syncBucketCount)
	for id, d := range view {
		b := careBucketOf(id)
		per[b] = append(per[b], id+"|"+d)
	}
	out := make([]string, syncBucketCount)
	for i, items := range per {
		sort.Strings(items)
		h := sha256.New()
		for _, it := range items {
			h.Write([]byte(it))
			h.Write([]byte{'\n'})
		}
		out[i] = hex.EncodeToString(h.Sum(nil)[:8])
	}
	return out
}

type syncBucketsMsg struct {
	Buckets []string `json:"buckets"`
}

type syncIndexReq struct {
	Buckets []int `json:"buckets"`
}

type syncIndexResp struct {
	Items map[string]string `json:"items"`
}

type syncPullReq struct {
	IDs []string `json:"ids"`
}

type syncPullResp struct {
	Wishes []CareWish `json:"wishes"`
	Next   int        `json:"next"` // 本页消费了请求里前几个 ID
}

type syncPushResp struct {
	Changed  int `json:"changed"`
	Rejected int `json:"rejected"`
}

// SyncBucketsHandler / SyncIndexHandler / SyncPullHandler / SyncPushHandler 是差量同步的服务端。
func (n *P2PCareNode) SyncBucketsHandler(w http.ResponseWriter, r *http.Request) {
	var req syncBucketsMsg
	if !decodeSyncBody(w, r, &req, 64<<10) {
		return
	}
	writeSyncJSON(w, syncBucketsMsg{Buckets: bucketDigests(n.deltaView())})
}

func (n *P2PCareNode) SyncIndexHandler(w http.ResponseWriter, r *http.Request) {
	var req syncIndexReq
	if !decodeSyncBody(w, r, &req, 64<<10) {
		return
	}
	want := map[int]bool{}
	for _, b := range req.Buckets {
		want[b] = true
	}
	items := map[string]string{}
	for id, d := range n.deltaView() {
		if want[careBucketOf(id)] {
			items[id] = d
		}
	}
	if len(items) > syncIndexMaxItems {
		http.Error(w, "index too large", http.StatusRequestEntityTooLarge)
		return
	}
	writeSyncJSON(w, syncIndexResp{Items: items})
}

func (n *P2PCareNode) SyncPullHandler(w http.ResponseWriter, r *http.Request) {
	var req syncPullReq
	if !decodeSyncBody(w, r, &req, 64<<10) {
		return
	}
	if len(req.IDs) > syncPullMaxIDs {
		http.Error(w, "too many ids", http.StatusRequestEntityTooLarge)
		return
	}
	resp := syncPullResp{Wishes: []CareWish{}}
	size := 0
	n.mu.RLock()
	for i, id := range req.IDs {
		wish, ok := n.state.Wishes[id]
		if !ok {
			resp.Next = i + 1
			continue
		}
		wish = n.signedForExport(wish)
		raw, _ := json.Marshal(wish)
		if len(resp.Wishes) > 0 && size+len(raw) > SyncPageBytes {
			break
		}
		resp.Wishes = append(resp.Wishes, wish)
		size += len(raw) + 1
		resp.Next = i + 1
	}
	n.mu.RUnlock()
	writeSyncJSON(w, resp)
}

func (n *P2PCareNode) SyncPushHandler(w http.ResponseWriter, r *http.Request) {
	var req CareNodeState
	if !decodeSyncBody(w, r, &req, SyncPageBytes+64<<10) {
		return
	}
	changed, rejected, err := n.MergeRemoteStateErr(req)
	if err != nil {
		http.Error(w, "sync persist failed", http.StatusInternalServerError)
		return
	}
	writeSyncJSON(w, syncPushResp{Changed: changed, Rejected: rejected})
}

func decodeSyncBody(w http.ResponseWriter, r *http.Request, v any, limit int64) bool {
	if err := json.NewDecoder(io.LimitReader(r.Body, limit)).Decode(v); err != nil {
		http.Error(w, "bad sync payload", http.StatusBadRequest)
		return false
	}
	return true
}

func writeSyncJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

// ---- 客户端 ----

type deltaClient struct {
	n    *P2PCareNode
	base string
	hc   *http.Client
}

// post 发一个 JSON 请求并解码响应。404/405/501 视为对端没有差量接口。
func (c *deltaClient) post(path string, in, out any) error {
	body, _ := json.Marshal(in)
	resp, err := c.hc.Post(c.base+path, "application/json", bytes.NewReader(body))
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusNotFound, http.StatusMethodNotAllowed, http.StatusNotImplemented:
		return ErrDeltaUnsupported
	default:
		return fmt.Errorf("peer sync: HTTP %d", resp.StatusCode)
	}
	return json.NewDecoder(io.LimitReader(resp.Body, SyncPageBytes+64<<10)).Decode(out)
}

// syncDelta 与对端做一次差量同步，返回本机这边变更的愿数。
func (n *P2PCareNode) syncDelta(base string, hc *http.Client) (int, error) {
	c := &deltaClient{n: n, base: base, hc: hc}
	var remoteB syncBucketsMsg
	local := n.deltaView()
	if err := c.post(SyncBucketsPath, syncBucketsMsg{Buckets: bucketDigests(local)}, &remoteB); err != nil {
		return 0, err
	}
	if len(remoteB.Buckets) != syncBucketCount {
		// 对端对未知路径也回 200（不是差量同步的实现）：当作没有差量接口，退回整份同步
		return 0, ErrDeltaUnsupported
	}
	mine := bucketDigests(local)
	var diff []int
	for i := range mine {
		if mine[i] != remoteB.Buckets[i] {
			diff = append(diff, i)
		}
	}
	total := 0
	for len(diff) > 0 {
		k := min(syncIndexGroup, len(diff))
		group := diff[:k]
		diff = diff[k:]
		ch, err := c.syncGroup(group)
		total += ch
		if err != nil {
			return total, err
		}
	}
	return total, nil
}

func (c *deltaClient) syncGroup(group []int) (int, error) {
	var idx syncIndexResp
	if err := c.post(SyncIndexPath, syncIndexReq{Buckets: group}, &idx); err != nil {
		return 0, err
	}
	inGroup := map[int]bool{}
	for _, b := range group {
		inGroup[b] = true
	}
	local := map[string]string{}
	for id, d := range c.n.deltaView() {
		if inGroup[careBucketOf(id)] {
			local[id] = d
		}
	}
	var pull, push []string
	for id, d := range idx.Items {
		if !inGroup[careBucketOf(id)] {
			continue // 对端塞来不在所问桶里的 ID：不理
		}
		if ld, ok := local[id]; !ok || ld != d {
			pull = append(pull, id)
		}
	}
	for id, d := range local {
		if rd, ok := idx.Items[id]; !ok || rd != d {
			push = append(push, id)
		}
	}
	sort.Strings(pull)
	sort.Strings(push)
	changed, err := c.pullAll(pull)
	if err != nil {
		return changed, err
	}
	return changed, c.pushAll(push)
}

func (c *deltaClient) pullAll(ids []string) (int, error) {
	changed := 0
	for len(ids) > 0 {
		batch := ids[:min(syncPullMaxIDs, len(ids))]
		var resp syncPullResp
		if err := c.post(SyncPullPath, syncPullReq{IDs: batch}, &resp); err != nil {
			return changed, err
		}
		if resp.Next <= 0 || resp.Next > len(batch) {
			return changed, fmt.Errorf("peer sync: bad pull cursor %d", resp.Next)
		}
		ws := make(map[string]CareWish, len(resp.Wishes))
		for _, w := range resp.Wishes {
			ws[w.ID] = w
		}
		ch, _, err := c.n.MergeRemoteStateErr(CareNodeState{Wishes: ws})
		if err != nil {
			return changed, err
		}
		changed += ch
		ids = ids[resp.Next:]
	}
	return changed, nil
}

func (c *deltaClient) pushAll(ids []string) error {
	snap, _ := c.n.Snapshot()
	page := map[string]CareWish{}
	size := 0
	flush := func() error {
		if len(page) == 0 {
			return nil
		}
		var out syncPushResp
		err := c.post(SyncPushPath, CareNodeState{NodeID: snap.NodeID, Wishes: page}, &out)
		page, size = map[string]CareWish{}, 0
		return err
	}
	for _, id := range ids {
		w, ok := snap.Wishes[id]
		if !ok {
			continue
		}
		raw, _ := json.Marshal(w)
		if len(page) > 0 && (size+len(raw) > SyncPageBytes || len(page) >= MaxSyncNewWishes) {
			if err := flush(); err != nil {
				return err
			}
		}
		page[id] = w
		size += len(raw) + 1
	}
	return flush()
}

func newSyncClient() *http.Client {
	// A redirect must never forward the snapshot beyond the approved peer.
	return &http.Client{Timeout: 30 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}
