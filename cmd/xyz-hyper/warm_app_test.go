package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	core "github.com/zxx820102-create/xyz-kernel/kernel"
)

func jsonPost(path string, body io.Reader) *http.Request {
	req := httptest.NewRequest(http.MethodPost, path, body)
	req.Header.Set("Content-Type", "application/json")
	return req
}

func warmRequest(t *testing.T, h http.Handler, method, path, body string, want int) string {
	t.Helper()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(method, path, bytes.NewBufferString(body))
	if method == http.MethodPost {
		req.Header.Set("Content-Type", "application/json")
	}
	h.ServeHTTP(rec, req)
	if rec.Code != want {
		t.Fatalf("%s %s: got %d, want %d: %s", method, path, rec.Code, want, rec.Body)
	}
	return rec.Body.String()
}

func TestWarmAppGuildSurvivesRestart(t *testing.T) {
	dir := t.TempDir()
	open := func() (http.Handler, core.GuildTask) {
		t.Helper()
		h, err := newWarmHumanAppHandler(dir)
		if err != nil {
			t.Fatal(err)
		}
		var state struct {
			Tasks []core.GuildTask `json:"guild_tasks"`
		}
		body := warmRequest(t, h, http.MethodGet, "/api/state", "", http.StatusOK)
		if err := json.Unmarshal([]byte(body), &state); err != nil || len(state.Tasks) != 1 {
			t.Fatalf("expected one guild task, got %v (err=%v)", state.Tasks, err)
		}
		return h, state.Tasks[0]
	}
	h, task := open()
	if task.TaskID == "" || task.Completed {
		t.Fatalf("expected a pending task, got %+v", task)
	}
	body := warmRequest(t, h, http.MethodPost, "/api/guild/verify", `{"task_id":"`+task.TaskID+`"}`, http.StatusOK)
	if body != "{\"ok\":true}\n" {
		t.Fatalf("verify response: %q", body)
	}
	_, saved := open()
	if saved.TaskID != task.TaskID || !saved.Completed || saved.VerifierID != "我" {
		t.Fatalf("unexpected task after restart: %+v", saved)
	}
}

func TestWarmAppPeerSync(t *testing.T) {
	peer, err := newWarmHumanAppHandler(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(peer)
	defer server.Close()
	t.Setenv("XYZ_SYNC_PEERS", server.URL)
	local, err := newWarmHumanAppHandler(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	warmRequest(t, peer, http.MethodPost, "/api/wish", `{"text":"peer wish"}`, http.StatusOK)
	warmRequest(t, local, http.MethodPost, "/api/sync-peer", `{"peer_url":" `+server.URL+`/ "}`, http.StatusOK)
	body := warmRequest(t, local, http.MethodGet, "/api/state", "", http.StatusOK)
	if !strings.Contains(body, `"text":"peer wish"`) {
		t.Fatal("synced wish missing from local state")
	}
}

func TestWarmAppRejectedRequests(t *testing.T) {
	h, err := newWarmHumanAppHandler(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ path, body, message string }{
		{"/api/wish", `{"text":" "}`, "请写下一句心愿"},
		{"/api/offer", `{}`, "参数不完整"},
		{"/api/confirm", `{"wish_id":"missing"}`, "ERR_WISH_NOT_FOUND:missing"},
		{"/api/bounty/post", `{"title":"test","amount":0}`, "请输入悬赏标题与积分"},
		{"/api/guild/verify", `{`, "bad req"},
		{"/api/dm/send", `{"text":" "}`, "请输入消息"},
		{"/api/sync-peer", `{}`, "请输入好友节点地址"},
		{"/p2p/sync", `{`, "bad sync payload"},
	} {
		got := warmRequest(t, h, http.MethodPost, tc.path, tc.body, http.StatusBadRequest)
		if got != tc.message+"\n" {
			t.Errorf("%s: got %q, want %q", tc.path, got, tc.message+"\n")
		}
	}
}

func TestWarmPWAFullHTTPE2EAndRestartPersistence(t *testing.T) {
	dataDir := t.TempDir()
	h, err := newWarmHumanAppHandler(dataDir)
	if err != nil {
		t.Fatalf("newWarmHumanAppHandler: %v", err)
	}

	// 1. PWA Manifest + Root HTML + Initial State
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/manifest.json", nil))
	if rec.Code != 200 {
		t.Fatalf("manifest status=%d", rec.Code)
	}
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != 200 || !bytes.Contains(rec.Body.Bytes(), []byte("愿每一份善意都被看见")) {
		t.Fatalf("root HTML failed: code=%d", rec.Code)
	}

	// 2. Post Wish -> Offer Help -> Wish-Maker Gratitude Confirm（同一台机上：能走完，但不算真实互助）。
	//    两个节点互相同步的真实路径见 TestA2TwoNodeRealHelpReplyAndCredits。
	rec = localPost(t, h, "/api/wish", "", map[string]string{"author": "我", "text": "愿世界更温暖"}, 200)
	var wResp map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &wResp)
	wid := wResp["id"].(string)
	token := rec.Header().Get("X-Warm-Self")

	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, jsonPost("/api/offer", bytes.NewBufferString(`{"wish_id":"`+wid+`","helper":"朋友","message":"我来帮"}`)))
	if rec.Code != 200 {
		t.Fatalf("offer failed: %d %s", rec.Code, rec.Body.String())
	}
	localPost(t, h, "/api/confirm", "", map[string]string{"wish_id": wid, "gratitude": "谢谢你"}, 403)
	localPost(t, h, "/api/confirm", token, map[string]string{"wish_id": wid, "gratitude": "谢谢你"}, 200)
	if warmState(t, h)["confirmed_helps"] != float64(0) {
		t.Fatal("同机自帮自确认被算成了真实互助")
	}

	// 3. Post Escrowed Bounty + Verify Persistence across Restart!
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, jsonPost("/api/bounty/post", bytes.NewBufferString(`{"title":"持久悬赏测试","amount":12}`)))
	if rec.Code != 200 {
		t.Fatalf("bounty post failed: %d %s", rec.Code, rec.Body.String())
	}
	// Re-open handler on same dataDir -> bounty MUST survive restart!
	h2, err := newWarmHumanAppHandler(dataDir)
	if err != nil {
		t.Fatalf("reopen handler: %v", err)
	}
	rec = httptest.NewRecorder()
	h2.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/state", nil))
	if !bytes.Contains(rec.Body.Bytes(), []byte("持久悬赏测试")) {
		t.Fatalf("bounty did NOT persist across restart!")
	}

	// 4. Burn-After-Read DM (1st read = 200, 2nd read = 410 Gone!)
	rec = httptest.NewRecorder()
	h2.ServeHTTP(rec, jsonPost("/api/dm/send", bytes.NewBufferString(`{"text":"密信","burn":true}`)))
	var dmResp map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &dmResp)
	mid := dmResp["id"].(string)
	rec = httptest.NewRecorder()
	h2.ServeHTTP(rec, jsonPost("/api/dm/read?id="+mid, nil))
	if rec.Code != 200 || !bytes.Contains(rec.Body.Bytes(), []byte("密信")) {
		t.Fatalf("DM first read failed: %d", rec.Code)
	}
	rec = httptest.NewRecorder()
	h2.ServeHTTP(rec, jsonPost("/api/dm/read?id="+mid, nil))
	if rec.Code != http.StatusGone {
		t.Fatalf("expected 410 Gone on second read of burn-after-read DM, got %d", rec.Code)
	}

	// 5. Export Sovereign Pocket .xyz + LHI Live Routes + Doctor + Sig
	rec = httptest.NewRecorder()
	h2.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/export.xyz", nil))
	if rec.Code != 200 || len(rec.Body.Bytes()) < 40 {
		t.Fatalf("export.xyz failed: %d", rec.Code)
	}

	lhiMux := http.NewServeMux()
	registerLHIRoutes(lhiMux, newSSEHub())
	rec = httptest.NewRecorder()
	lhiMux.ServeHTTP(rec, jsonPost("/api/lhi/event?kind=care", nil))
	if rec.Code != 200 || !bytes.Contains(rec.Body.Bytes(), []byte("current_index")) {
		t.Fatalf("LHI live route failed: %d", rec.Code)
	}
	if findings := runCodeSelfDoctor("../../kernel"); len(findings) != 0 {
		t.Fatalf("expected 0 doctor findings, got %+v", findings)
	}
}
