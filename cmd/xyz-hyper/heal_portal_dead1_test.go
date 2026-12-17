package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	core "github.com/zxx820102-create/xyz-kernel/kernel"
)

func healDo(h http.Handler, method, path, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if method == http.MethodPost {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func healPostWish(t *testing.T, h http.Handler, text string, public bool) string {
	t.Helper()
	b, _ := json.Marshal(map[string]any{"text": text, "public": public})
	rec := healDo(h, http.MethodPost, "/api/wish", string(b))
	if rec.Code != http.StatusOK {
		t.Fatalf("post wish: %d %s", rec.Code, rec.Body)
	}
	var out struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || out.ID == "" {
		t.Fatalf("no id: %s", rec.Body)
	}
	return out.ID
}

func newHealSrv(t *testing.T, dir string) *HealingPortalServer {
	t.Helper()
	srv, err := NewHealingPortalServer(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = srv.Shutdown() })
	return srv
}

// 全套路由从门户 handler 一路走到 kernel：登记帮手、配对、确认、导出 .xyz、撤回。
func TestDead1HealPortalOfferMatchConfirmExportWithdrawE2E(t *testing.T) {
	srv := newHealSrv(t, t.TempDir())
	h := srv.Handler()
	pubID := healPostWish(t, h, "愿世界多一点光", true)
	privID := healPostWish(t, h, "私密心事-DEAD1", false)

	if rec := healDo(h, http.MethodPost, "/api/offer", `{"helper_id":"helper-bob","tag":"healing/wish","capacity":3}`); rec.Code != http.StatusOK {
		t.Fatalf("offer: %d %s", rec.Code, rec.Body)
	}
	if rec := healDo(h, http.MethodPost, "/api/offer", `{"helper_id":"","tag":"x","capacity":1}`); rec.Code != http.StatusBadRequest {
		t.Fatalf("empty helper accepted: %d", rec.Code)
	}

	rec := healDo(h, http.MethodGet, "/api/match?id="+pubID, "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "helper-bob") {
		t.Fatalf("match: %d %s", rec.Code, rec.Body)
	}
	if strings.Contains(rec.Body.String(), "愿世界") {
		t.Fatal("match leaked wish text")
	}

	// 私愿：match / confirm / 不存在的愿，三者答得一模一样，不暴露私愿存在
	missing := healDo(h, http.MethodGet, "/api/match?id=00000000000000000000", "")
	privMatch := healDo(h, http.MethodGet, "/api/match?id="+privID, "")
	if privMatch.Code != http.StatusNotFound || privMatch.Body.String() != missing.Body.String() || missing.Code != http.StatusNotFound {
		t.Fatalf("private wish revealed by match: %d %q vs %d %q", privMatch.Code, privMatch.Body, missing.Code, missing.Body)
	}
	if rec := healDo(h, http.MethodPost, "/api/confirm", `{"id":"`+privID+`","helper_id":"helper-bob"}`); rec.Code != http.StatusNotFound {
		t.Fatalf("private wish confirmable: %d", rec.Code)
	}

	// 确认：helper 不能是愿主自己；请求里夹带 caller_id 一律拒；正常确认成功
	if rec := healDo(h, http.MethodPost, "/api/confirm", `{"id":"`+pubID+`","helper_id":"visitor"}`); rec.Code != http.StatusBadRequest {
		t.Fatalf("self-helper accepted: %d", rec.Code)
	}
	if rec := healDo(h, http.MethodPost, "/api/confirm", `{"id":"`+pubID+`","helper_id":"helper-bob","caller_id":"helper-bob"}`); rec.Code != http.StatusBadRequest {
		t.Fatalf("caller_id smuggling accepted: %d", rec.Code)
	}
	if w, _ := srv.sea.LookupWish(pubID); w.Fulfilled {
		t.Fatal("rejected confirms still fulfilled the wish")
	}
	if rec := healDo(h, http.MethodPost, "/api/confirm", `{"id":"`+pubID+`","helper_id":"helper-bob"}`); rec.Code != http.StatusOK {
		t.Fatalf("confirm: %d %s", rec.Code, rec.Body)
	}
	if w, _ := srv.sea.LookupWish(pubID); !w.Fulfilled || w.HelperID != "helper-bob" {
		t.Fatalf("confirm not recorded: %+v", w)
	}
	if rec := healDo(h, http.MethodGet, "/api/wishes", ""); !strings.Contains(rec.Body.String(), `"fulfilled":true`) {
		t.Fatalf("/api/wishes does not show fulfilment: %s", rec.Body)
	}

	// 导出 .xyz：能验过、只有公开愿
	rec = healDo(h, http.MethodGet, "/api/export.xyz", "")
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "application/octet-stream" {
		t.Fatalf("export: %d %s", rec.Code, rec.Header().Get("Content-Type"))
	}
	out := filepath.Join(t.TempDir(), "sea.xyz")
	if err := os.WriteFile(out, rec.Body.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	capsule, _, _, err := core.ImportAndVerifyCapsule(out)
	if err != nil {
		t.Fatalf("exported capsule does not verify: %v", err)
	}
	var all bytes.Buffer
	for _, b := range capsule.Blobs {
		all.Write(b)
	}
	if !strings.Contains(all.String(), "愿世界多一点光") {
		t.Fatal("public wish missing from the capsule")
	}
	if strings.Contains(all.String(), "私密心事") || bytes.Contains(rec.Body.Bytes(), []byte("私密心事")) {
		t.Fatal("private wish leaked into the exported capsule")
	}

	// 撤回：愿主撤回后列表、配对都没有了
	if rec := healDo(h, http.MethodGet, "/api/read?id="+pubID, ""); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"fulfilled":true`) {
		t.Fatalf("read after confirm: %d %s", rec.Code, rec.Body)
	}
	if rec := healDo(h, http.MethodPost, "/api/withdraw", `{"id":"`+pubID+`"}`); rec.Code != http.StatusOK {
		t.Fatalf("withdraw: %d %s", rec.Code, rec.Body)
	}
	if rec := healDo(h, http.MethodGet, "/api/match?id="+pubID, ""); rec.Code != http.StatusNotFound {
		t.Fatalf("withdrawn wish still matchable: %d", rec.Code)
	}
	var list struct {
		Count int `json:"public_count"`
	}
	_ = json.Unmarshal(healDo(h, http.MethodGet, "/api/wishes", "").Body.Bytes(), &list)
	if list.Count != 0 {
		t.Fatalf("withdrawn wish still listed: %d", list.Count)
	}
	if rec := healDo(h, http.MethodPost, "/api/withdraw", `{"id":"`+pubID+`"}`); rec.Code != http.StatusNotFound {
		t.Fatalf("second withdraw: %d", rec.Code)
	}
}

// 反向：别人的愿，本门户的愿主既不能确认也不能撤回；方法不对被拦。
func TestDead1HealPortalStrangersWishCannotBeConfirmedOrWithdrawn(t *testing.T) {
	srv := newHealSrv(t, t.TempDir())
	h := srv.Handler()
	other, err := srv.sea.PostWishDurable("stranger", "healing/wish", "别人的愿", true)
	if err != nil {
		t.Fatal(err)
	}
	if rec := healDo(h, http.MethodPost, "/api/confirm", `{"id":"`+other.ID+`","helper_id":"helper-bob"}`); rec.Code != http.StatusForbidden {
		t.Fatalf("someone else's wish confirmed: %d %s", rec.Code, rec.Body)
	}
	if w, _ := srv.sea.LookupWish(other.ID); w.Fulfilled {
		t.Fatal("someone else's wish got fulfilled")
	}
	if rec := healDo(h, http.MethodPost, "/api/withdraw", `{"id":"`+other.ID+`"}`); rec.Code != http.StatusForbidden {
		t.Fatalf("someone else's wish withdrawn: %d", rec.Code)
	}
	if _, ok := srv.sea.LookupWish(other.ID); !ok {
		t.Fatal("someone else's wish disappeared")
	}
	for _, c := range []struct{ m, p string }{
		{http.MethodGet, "/api/confirm"}, {http.MethodGet, "/api/offer"}, {http.MethodGet, "/api/withdraw"},
		{http.MethodPost, "/api/match"}, {http.MethodPost, "/api/export.xyz"},
	} {
		if rec := healDo(h, c.m, c.p, "{}"); rec.Code != http.StatusMethodNotAllowed {
			t.Fatalf("%s %s: %d, want 405", c.m, c.p, rec.Code)
		}
	}
}

// 同一套鉴权：新路由没有口令一律 403，带口令才进。
func TestDead1HealPortalNewRoutesNeedTheLocalToken(t *testing.T) {
	srv := newHealSrv(t, t.TempDir())
	ts := httptest.NewServer(guardWithToken(srv.Handler(), "tok-dead1-tok-dead1"))
	defer ts.Close()
	do := func(method, path, body, token string) int {
		req, _ := http.NewRequest(method, ts.URL+path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		return resp.StatusCode
	}
	routes := []struct{ m, p, b string }{
		{http.MethodPost, "/api/confirm", `{"id":"x","helper_id":"h"}`},
		{http.MethodPost, "/api/offer", `{"helper_id":"h","tag":"t","capacity":1}`},
		{http.MethodGet, "/api/match?id=x", ""},
		{http.MethodGet, "/api/read?id=x", ""},
		{http.MethodGet, "/api/export.xyz", ""},
		{http.MethodPost, "/api/withdraw", `{"id":"x"}`},
	}
	for _, r := range routes {
		if code := do(r.m, r.p, r.b, ""); code != http.StatusForbidden {
			t.Fatalf("%s %s without token: %d, want 403", r.m, r.p, code)
		}
		if code := do(r.m, r.p, r.b, "wrong-token-wrong-token"); code != http.StatusForbidden {
			t.Fatalf("%s %s wrong token: %d, want 403", r.m, r.p, code)
		}
		if code := do(r.m, r.p, r.b, "tok-dead1-tok-dead1"); code == http.StatusForbidden {
			t.Fatalf("%s %s with the token still 403", r.m, r.p)
		}
	}
}

// 忘得掉：撤回的愿（公开与私密）关掉重开后仍不在；没撤回的还在；关门时做过 Checkpoint。
func TestDead1HealPortalWithdrawnWishStaysGoneAfterRestart(t *testing.T) {
	dir := t.TempDir()
	srv, err := NewHealingPortalServer(dir)
	if err != nil {
		t.Fatal(err)
	}
	h := srv.Handler()
	keep := healPostWish(t, h, "留下的公开愿", true)
	gone := healPostWish(t, h, "要撤回的公开愿", true)
	priv := healPostWish(t, h, "要撤回的私愿", false)
	for _, id := range []string{gone, priv} {
		if rec := healDo(h, http.MethodPost, "/api/withdraw", `{"id":"`+id+`"}`); rec.Code != http.StatusOK {
			t.Fatalf("withdraw %s: %d %s", id, rec.Code, rec.Body)
		}
	}
	if err := srv.Shutdown(); err != nil {
		t.Fatal(err)
	}
	if err := srv.Shutdown(); err != nil {
		t.Fatalf("second Shutdown: %v", err)
	}
	cps, _ := filepath.Glob(filepath.Join(dir, "store", "shards", "shard_*", "checkpoint.midx"))
	if len(cps) == 0 {
		t.Fatal("Shutdown did not Checkpoint (no checkpoint.midx)")
	}

	srv2 := newHealSrv(t, dir)
	h2 := srv2.Handler()
	if rec := healDo(h2, http.MethodGet, "/api/match?id="+keep, ""); rec.Code != http.StatusOK {
		t.Fatalf("kept wish lost after restart: %d", rec.Code)
	}
	// 重开后读得回：公开愿从存储读（含确认状态）；撤回的、私密的、不存在的一律 404
	if rec := healDo(h2, http.MethodGet, "/api/read?id="+keep, ""); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "留下的公开愿") {
		t.Fatalf("kept wish unreadable after restart: %d %s", rec.Code, rec.Body)
	}
	for _, id := range []string{gone, priv, "00000000000000000000"} {
		if rec := healDo(h2, http.MethodGet, "/api/read?id="+id, ""); rec.Code != http.StatusNotFound {
			t.Fatalf("/api/read answered for %s: %d %s", id, rec.Code, rec.Body)
		}
	}
	if rec := healDo(h2, http.MethodGet, "/api/match?id="+gone, ""); rec.Code != http.StatusNotFound {
		t.Fatalf("withdrawn public wish is back after restart: %d", rec.Code)
	}
	if _, ok := srv2.sea.LookupWish(gone); ok {
		t.Fatal("withdrawn public wish replayed")
	}
	if _, err := srv2.sea.ReadPrivateWish(priv); err == nil {
		t.Fatal("withdrawn private wish still decrypts after restart")
	}
	raw, _ := os.ReadFile(filepath.Join(dir, "public_wishes.jsonl"))
	if strings.Contains(string(raw), gone) || !strings.Contains(string(raw), keep) {
		t.Fatalf("public log wrong after withdraw: %s", raw)
	}
	// 第二次关、第三次开：旧 checkpoint 里的键不能因为再压一次而丢
	if err := srv2.Shutdown(); err != nil {
		t.Fatal(err)
	}
	srv3 := newHealSrv(t, dir)
	if rec := healDo(srv3.Handler(), http.MethodGet, "/api/match?id="+keep, ""); rec.Code != http.StatusOK {
		t.Fatalf("kept wish lost after the second checkpoint: %d", rec.Code)
	}
}

// heal --read-private：明文只给终端，不建钥匙、不建库，读得出、读错得停。
func TestDead1HealReadPrivateOffline(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	dir, err := healDataDir()
	if err != nil {
		t.Fatal(err)
	}
	srv, err := NewHealingPortalServer(dir)
	if err != nil {
		t.Fatal(err)
	}
	id := healPostWish(t, srv.Handler(), "写给明天的私愿-DEAD1", false)
	if err := srv.Shutdown(); err != nil {
		t.Fatal(err)
	}

	run := func(args []string, tty bool) (int, bool, string, string) {
		var o, e bytes.Buffer
		code, handled := healOffline(args, &o, &e, tty)
		return code, handled, o.String(), e.String()
	}
	if code, handled, out, _ := run([]string{"xyz-hyper", "heal", "--read-private", id}, true); !handled || code != 0 ||
		!strings.Contains(out, "写给明天的私愿-DEAD1") {
		t.Fatalf("read-private: handled=%v code=%d out=%q", handled, code, out)
	}
	if code, _, out, errs := run([]string{"xyz-hyper", "heal", "--read-private", "priv_wish/" + id}, true); code != 0 || !strings.Contains(out, id) {
		t.Fatalf("priv_wish/ prefix: %d %q %q", code, out, errs)
	}
	if code, _, out, errs := run([]string{"xyz-hyper", "heal", "--read-private", id}, false); code != 2 || out != "" || !strings.Contains(errs, "不是终端") {
		t.Fatalf("non-terminal stdout must refuse: %d out=%q err=%q", code, out, errs)
	}
	if code, _, out, _ := run([]string{"xyz-hyper", "heal", "--read-private", "00000000000000000000"}, true); code != 1 || out != "" {
		t.Fatalf("unknown id: %d %q", code, out)
	}
	if code, _, _, _ := run([]string{"xyz-hyper", "heal", "--read-private", "../../etc/passwd"}, true); code != 2 {
		t.Fatalf("bad id shape accepted: %d", code)
	}
	if code, _, _, _ := run([]string{"xyz-hyper", "heal", "--read-private"}, true); code != 2 {
		t.Fatalf("missing id accepted: %d", code)
	}
	if _, handled, _, _ := run([]string{"xyz-hyper", "heal", "127.0.0.1:0"}, true); handled {
		t.Fatal("a plain heal start was taken for an offline action")
	}
	// 没有库的机器：不许顺手建钥匙
	empty := t.TempDir()
	var o, e bytes.Buffer
	if code := readPrivateWish(empty, id, &o, &e, true); code != 1 {
		t.Fatalf("no store: %d", code)
	}
	if _, err := os.Stat(filepath.Join(empty, "healing.key")); err == nil {
		t.Fatal("read-private created a key on a machine without a store")
	}
}

// 从真入口（命令表里的 heal）走进去：测试二进制自己当子进程，标准输出是管道，必须拒绝。
func TestDead1HealEntryRefusesPlaintextToPipe(t *testing.T) {
	if os.Getenv("XYZ_DEAD1_ENTRY") == "1" {
		buildCommandTable()["heal"]([]string{"xyz-hyper", "heal", "--read-private", "0123456789abcdef0123"})
		return
	}
	home := t.TempDir()
	cmd := exec.Command(os.Args[0], "-test.run=^TestDead1HealEntryRefusesPlaintextToPipe$")
	cmd.Env = append(os.Environ(), "XYZ_DEAD1_ENTRY=1", "HOME="+home, "USERPROFILE="+home)
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	err := cmd.Run()
	ee, ok := err.(*exec.ExitError)
	if !ok || ee.ExitCode() != 2 || !strings.Contains(errb.String(), "不是终端") {
		t.Fatalf("entry did not refuse: err=%v stderr=%q", err, errb.String())
	}
}
