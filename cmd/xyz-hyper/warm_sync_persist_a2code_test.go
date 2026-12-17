package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"runtime"
	"testing"

	core "github.com/zxx820102-create/xyz-kernel/kernel"
)

// A2CODE 第 3 件 (d)：/api/sync-peer 合并后写盘失败要回 500，不能报"同步成功"而重启后全没。
func TestSyncPeerRoutePersistFailureIs500(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("需要能用权限位挡住写入的非 root 类 Unix 环境")
	}
	remote := core.CareNodeState{NodeID: "peernode", Wishes: map[string]core.CareWish{
		"good0001": peerWish("good0001", "对端的一句正常愿"),
	}}
	peer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(remote)
	}))
	defer peer.Close()
	t.Setenv("XYZ_SYNC_PEERS", peer.URL)
	dir := t.TempDir()
	h, err := newWarmHumanAppHandler(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(dir, 0o700)
	body, _ := json.Marshal(map[string]string{"peer_url": peer.URL})
	warmRequest(t, h, http.MethodPost, "/api/sync-peer", string(body), http.StatusInternalServerError)
}

// 差量同步新路径要能走通 warm 门户的路由表、方法表和请求体上限。
func TestWarmDeltaSyncRoutesAndLimits(t *testing.T) {
	for _, p := range []string{core.SyncBucketsPath, core.SyncIndexPath, core.SyncPullPath, core.SyncPushPath} {
		if warmMethods[p] != http.MethodPost {
			t.Errorf("%s 应登记为 POST", p)
		}
		lim := bodyLimit(p)
		if p == core.SyncPushPath {
			if lim <= core.SyncPageBytes || lim > 1<<20+64<<10 {
				t.Errorf("%s 上限应在一页之上、1 MiB 附近：%d", p, lim)
			}
		} else if lim != maxWriteBody {
			t.Errorf("%s 上限应仍是 64 KiB：%d", p, lim)
		}
	}
	if bodyLimit("/p2p/sync") != maxSyncBody || maxSyncBody != 4<<20 {
		t.Errorf("整份同步的 4 MiB 上限不许动")
	}
	a, err := core.OpenP2PCareNode(t.TempDir(), "甲")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.PostWish("甲", "走 warm 门户同步的一句愿"); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	h, err := newWarmHumanAppHandler(dir)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(h)
	defer srv.Close()
	if _, err := a.SyncWithPeer(srv.URL); err != nil {
		t.Fatal(err)
	}
	got := pushToSync(t, h)
	found := false
	for _, w := range got.Wishes {
		if w.Text == "走 warm 门户同步的一句愿" {
			found = true
		}
	}
	if !found {
		t.Errorf("经差量同步推来的愿没有出现在 warm 门户里")
	}
}
