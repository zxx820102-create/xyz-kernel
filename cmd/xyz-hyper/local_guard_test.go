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
)

func envOf(m map[string]string) func(string) string { return func(k string) string { return m[k] } }

func TestResolveBindAuth(t *testing.T) {
	long := "a-long-enough-token"
	cases := []struct {
		name   string
		listen string
		lan    bool
		env    map[string]string
		wantOK bool
	}{
		{"回环 IPv4 默认可启动", "127.0.0.1:8788", false, nil, true},
		{"回环 IPv6 可启动", "[::1]:8788", false, nil, true},
		{"localhost 可启动", "localhost:8788", false, nil, true},
		{"0.0.0.0 无 --lan 拒绝", "0.0.0.0:8788", false, nil, false},
		{"空主机（全网卡）无 --lan 拒绝", ":8788", false, nil, false},
		{"IPv6 全网卡无 --lan 拒绝", "[::]:8788", false, nil, false},
		{"局域网地址无 --lan 拒绝", "192.168.1.8:8788", false, nil, false},
		{"有 --lan 但没设口令拒绝", "0.0.0.0:8788", true, nil, false},
		{"有 --lan 口令太短拒绝", "0.0.0.0:8788", true, map[string]string{lanTokenEnv: "short"}, false},
		{"有 --lan 且口令够长可启动", "0.0.0.0:8788", true, map[string]string{lanTokenEnv: long}, true},
		{"没带 --lan 即使设了口令也拒绝", "0.0.0.0:8788", false, map[string]string{lanTokenEnv: long}, false},
		{"地址写错也拒绝", "not-an-address", false, nil, false},
	}
	for _, tc := range cases {
		tok, err := resolveBindAuth(tc.listen, tc.lan, envOf(tc.env))
		if (err == nil) != tc.wantOK {
			t.Errorf("%s: err=%v wantOK=%v", tc.name, err, tc.wantOK)
		}
		if tc.wantOK && tok == "" {
			t.Errorf("%s: 口令为空", tc.name)
		}
		if err != nil && !strings.Contains(err.Error(), "拒绝启动") {
			t.Errorf("%s: 报错没说清拒绝原因: %v", tc.name, err)
		}
	}
	a, _ := resolveBindAuth("127.0.0.1:1", false, envOf(nil))
	b, _ := resolveBindAuth("127.0.0.1:1", false, envOf(nil))
	if len(a) < 32 || a == b {
		t.Fatalf("自动口令应够长且每次不同: %q %q", a, b)
	}
}

func TestTakeLanFlag(t *testing.T) {
	got, lan := takeLanFlag([]string{"xyz-hyper", "app", "--lan", "0.0.0.0:1", "d"})
	if !lan || strings.Join(got, "|") != "xyz-hyper|app|0.0.0.0:1|d" {
		t.Fatalf("got %v lan=%v", got, lan)
	}
	if _, lan := takeLanFlag([]string{"xyz-hyper", "app"}); lan {
		t.Fatal("不该识别出 --lan")
	}
}

func TestTokenFileIs0600(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "d")
	p, err := writeTokenFile(dir, "tok")
	if err != nil {
		t.Fatal(err)
	}
	if st, _ := os.Stat(p); posixPermOnly() && st.Mode().Perm() != 0o600 { // Windows 由 ACL 管，Perm() 不反映，另开卡
		t.Fatalf("口令文件权限 %v", st.Mode().Perm())
	}
	// 已有宽权限文件也要收紧
	if err := os.Chmod(p, 0o644); err != nil {
		t.Fatal(err)
	}
	old, err := os.Stat(p)
	if err != nil {
		t.Fatal(err)
	}
	// 旧文件再挂一个硬链接：若实现是“穿过旧链接写”，硬链接里的内容会被改掉。
	// Windows 上 os.SameFile 对 os.Stat 的结果是按路径现查文件号，改名覆盖后新旧会误判为同一个，所以不能靠它。
	oldLink := p + ".oldlink"
	if err := os.Link(p, oldLink); err != nil {
		t.Fatal(err)
	}
	if _, err := writeTokenFile(dir, "tok2"); err != nil {
		t.Fatal(err)
	}
	st, err := os.Stat(p)
	if err != nil || (posixPermOnly() && st.Mode().Perm() != 0o600) || (posixPermOnly() && os.SameFile(old, st)) {
		t.Fatal("expected a fresh private token file")
	}
	if raw, err := os.ReadFile(oldLink); err != nil || string(raw) != "tok\n" {
		t.Fatalf("旧文件不该被穿过写: %q %v", raw, err)
	}
	if raw, err := os.ReadFile(p); err != nil || string(raw) != "tok2\n" {
		t.Fatalf("新口令没写进去: %q %v", raw, err)
	}
}

func guardedWarm(t *testing.T, dir string) (http.Handler, string) {
	t.Helper()
	inner, err := newWarmHumanAppHandler(dir)
	if err != nil {
		t.Fatal(err)
	}
	return guardWithToken(inner, "tok-for-test"), "tok-for-test"
}

func do(h http.Handler, method, path, body string, hdr map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, bytes.NewBufferString(body))
	if method == http.MethodPost {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestGuardNoTokenIs403(t *testing.T) {
	h, tok := guardedWarm(t, t.TempDir())
	paths := []struct{ m, p, b string }{
		{"GET", "/api/state", ""}, {"GET", "/", ""}, {"GET", "/api/export.xyz", ""},
		{"POST", "/api/wish", `{"text":"x"}`}, {"POST", "/api/bounty/post", `{"title":"t","amount":1}`},
		{"POST", "/api/dm/send", `{"text":"x"}`}, {"POST", "/api/dm/read?id=1", ""},
		{"POST", "/api/guild/verify", `{"task_id":"x"}`}, {"POST", "/p2p/sync", `{}`},
		{"POST", "/api/sync-peer", `{"peer_url":"http://127.0.0.1:1"}`},
	}
	for _, c := range paths {
		if rec := do(h, c.m, c.p, c.b, nil); rec.Code != 403 {
			t.Errorf("无口令 %s %s = %d，应为 403", c.m, c.p, rec.Code)
		}
		if rec := do(h, c.m, c.p, c.b, map[string]string{"Authorization": "Bearer wrong"}); rec.Code != 403 {
			t.Errorf("错口令 %s %s = %d，应为 403", c.m, c.p, rec.Code)
		}
	}
	// 数据不能在 403 的响应里泄漏
	rec := do(h, "GET", "/api/state", "", nil)
	if strings.Contains(rec.Body.String(), "wishes") || strings.Contains(rec.Body.String(), "远方的朋友") {
		t.Fatal("403 响应里不该有数据")
	}
	// 正确口令放行：Bearer / X-XYZ-Token / Basic 密码位
	for name, hdr := range map[string]map[string]string{
		"bearer": {"Authorization": "Bearer " + tok},
		"header": {"X-XYZ-Token": tok},
	} {
		if rec := do(h, "GET", "/api/state", "", hdr); rec.Code != 200 {
			t.Errorf("%s 口令应放行，得 %d", name, rec.Code)
		}
	}
	req := jsonPost("/p2p/sync", bytes.NewBufferString(`{}`))
	req.SetBasicAuth("peer", tok)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Errorf("Basic 认证（对端地址带口令）应放行，得 %d", rec.Code)
	}
	// manifest 是静态清单，免口令
	if rec := do(h, "GET", "/manifest.json", "", nil); rec.Code != 200 {
		t.Errorf("manifest 应免口令，得 %d", rec.Code)
	}
}

func TestGuardBrowserCookieFlow(t *testing.T) {
	h, tok := guardedWarm(t, t.TempDir())
	if rec := do(h, "GET", "/?token=wrong", "", nil); rec.Code != 403 {
		t.Fatalf("错口令链接应 403，得 %d", rec.Code)
	}
	rec := do(h, "GET", "/?token="+tok, "", nil)
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/" {
		t.Fatalf("带口令链接应 303 跳回 /，得 %d %q", rec.Code, rec.Header().Get("Location"))
	}
	ck := rec.Result().Cookies()
	if len(ck) != 1 || !ck[0].HttpOnly || ck[0].SameSite != http.SameSiteStrictMode || ck[0].Value != tok {
		t.Fatalf("cookie 应为 HttpOnly+SameSite=Strict: %+v", ck)
	}
	req := httptest.NewRequest("GET", "/api/state", nil)
	req.AddCookie(ck[0])
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("带 cookie 应放行，得 %d", rec.Code)
	}
	req = httptest.NewRequest("GET", "/", nil)
	req.AddCookie(ck[0])
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != 200 || !bytes.Contains(rec.Body.Bytes(), []byte("愿每一份善意都被看见")) {
		t.Fatalf("带 cookie 打开首页应 200 且页面不变，得 %d", rec.Code)
	}
}

func TestMutatingGETIs405(t *testing.T) {
	inner, err := newWarmHumanAppHandler(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"/api/wish", "/api/offer", "/api/confirm", "/api/bounty/post", "/api/guild/verify",
		"/api/dm/send", "/api/dm/read?id=x", "/api/sync-peer", "/p2p/sync"} {
		rec := do(inner, "GET", p, "", nil)
		if rec.Code != http.StatusMethodNotAllowed || rec.Header().Get("Allow") != "POST" {
			t.Errorf("GET %s = %d Allow=%q，应为 405/POST", p, rec.Code, rec.Header().Get("Allow"))
		}
	}
	if rec := do(inner, "POST", "/api/state", "", nil); rec.Code != 405 {
		t.Errorf("POST /api/state 应 405，得 %d", rec.Code)
	}
	// 阅后即焚：GET 读不能烧掉消息
	rec := do(inner, "POST", "/api/dm/send", `{"text":"密信","burn":true}`, nil)
	var r map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &r)
	id := r["id"].(string)
	if rec := do(inner, "GET", "/api/dm/read?id="+id, "", nil); rec.Code != 405 {
		t.Fatalf("GET 读私信应 405，得 %d", rec.Code)
	}
	if rec := do(inner, "POST", "/api/dm/read?id="+id, "", nil); rec.Code != 200 {
		t.Fatalf("GET 被拒后第一次 POST 读应仍可读，得 %d", rec.Code)
	}
}

func TestAtlasLiveMutatingGETIs405AndStateUntouched(t *testing.T) {
	mux := http.NewServeMux()
	registerLHIRoutes(mux, newSSEHub())
	h := onlyMethods(mux, atlasLiveMethods)
	read := func() string { return do(h, "GET", "/api/lhi/state", "", nil).Body.String() }
	before := read()
	for _, q := range []string{"kind=heal&nextday=1", "kind=care", "kind=crisis"} {
		if rec := do(h, "GET", "/api/lhi/event?"+q, "", nil); rec.Code != 405 {
			t.Fatalf("GET /api/lhi/event?%s = %d，应 405", q, rec.Code)
		}
	}
	for _, p := range []string{"/api/pulse", "/api/evolve", "/api/sync", "/api/doctor"} {
		if rec := do(h, "GET", p, "", nil); rec.Code != 405 {
			t.Fatalf("GET %s = %d，应 405", p, rec.Code)
		}
	}
	if after := read(); after != before {
		t.Fatalf("被拒的 GET 不该改指数账:\n%s\n%s", before, after)
	}
	if rec := do(h, "POST", "/api/lhi/event?kind=heal&nextday=1", "", nil); rec.Code != 200 {
		t.Fatalf("POST 应正常，得 %d", rec.Code)
	}
	if read() == before {
		t.Fatal("POST 之后指数账应有变化")
	}
	// 口令套在外面：无口令不能改账
	g := guardWithToken(h, "t")
	if rec := do(g, "POST", "/api/lhi/event?kind=heal", "", nil); rec.Code != 403 {
		t.Fatalf("无口令 POST 应 403，得 %d", rec.Code)
	}
	if rec := do(g, "GET", "/events", "", nil); rec.Code != 403 {
		t.Fatalf("无口令读 /events 应 403，得 %d", rec.Code)
	}
}

func readOnlyDir(t *testing.T) string {
	t.Helper()
	if os.Geteuid() == 0 {
		t.Skip("root 不受目录只读限制")
	}
	dir := t.TempDir()
	h, err := newWarmHumanAppHandler(dir) // 先在可写时初始化一遍，生成密钥与初始状态
	if err != nil || h == nil {
		t.Fatal(err)
	}
	blockWrites(t, dir, ".write-probe") // POSIX：chmod 0o555；Windows：把写盘目标占成同名目录
	return dir
}

func TestF10WriteFailureIsNot200AndRollsBack(t *testing.T) {
	dir := t.TempDir()
	if os.Geteuid() == 0 {
		t.Skip("root 不受目录只读限制")
	}
	h, err := newWarmHumanAppHandler(dir)
	if err != nil {
		t.Fatal(err)
	}
	unblock := blockWrites(t, dir, warmWriteTargets...) // POSIX：chmod 0o555；Windows：把写盘目标占成同名目录

	if rec := do(h, "POST", "/api/bounty/post", `{"title":"写不进去的悬赏","amount":5}`, nil); rec.Code != 500 {
		t.Fatalf("写盘失败的悬赏应 500，得 %d %s", rec.Code, rec.Body)
	}
	if rec := do(h, "POST", "/api/wish", `{"text":"写不进去的心愿"}`, nil); rec.Code != 500 {
		t.Fatalf("写盘失败的心愿应 500（不是 400/200），得 %d %s", rec.Code, rec.Body)
	}
	var taskID string
	{
		var st struct {
			Tasks []struct {
				TaskID string `json:"task_id"`
			} `json:"guild_tasks"`
		}
		_ = json.Unmarshal(do(h, "GET", "/api/state", "", nil).Body.Bytes(), &st)
		taskID = st.Tasks[0].TaskID
	}
	if rec := do(h, "POST", "/api/guild/verify", `{"task_id":"`+taskID+`"}`, nil); rec.Code != 500 {
		t.Fatalf("写盘失败的协作核验应 500，得 %d %s", rec.Code, rec.Body)
	}
	state := do(h, "GET", "/api/state", "", nil).Body.String()
	for _, ghost := range []string{"写不进去的悬赏", "写不进去的心愿"} {
		if strings.Contains(state, ghost) {
			t.Errorf("写盘失败后内存里不该留下 %q", ghost)
		}
	}
	if strings.Contains(state, `"completed": true`) || strings.Contains(state, `"Completed":true`) {
		t.Errorf("写盘失败后任务不该显示已完成: %s", state)
	}
	// 目录恢复可写后同样的请求应成功，证明回滚没把内存弄坏
	unblock()
	if rec := do(h, "POST", "/api/bounty/post", `{"title":"恢复后的悬赏","amount":5}`, nil); rec.Code != 200 {
		t.Fatalf("目录恢复后应成功，得 %d %s", rec.Code, rec.Body)
	}
}

func TestF10StartupProbeRejectsReadOnlyDir(t *testing.T) {
	dir := readOnlyDir(t)
	if _, err := newWarmHumanAppHandler(dir); err == nil || !strings.Contains(err.Error(), "不可写") {
		t.Fatalf("只读数据目录应在启动时报错，得 %v", err)
	}
}

func TestF11ExportIs0600AndLegacyTightened(t *testing.T) {
	dir := t.TempDir()
	legacy := filepath.Join(dir, "my-sovereign-pocket.xyz")
	if err := os.WriteFile(legacy, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(legacy, 0o644); err != nil {
		t.Fatal(err)
	}
	h, err := newWarmHumanAppHandler(dir)
	if err != nil {
		t.Fatal(err)
	}
	if st, _ := os.Stat(legacy); posixPermOnly() && st.Mode().Perm() != 0o600 { // Windows 由 ACL 管，另开卡
		t.Errorf("旧版 0644 导出件应在启动时收紧，得 %v", st.Mode().Perm())
	}
	if rec := do(h, "GET", "/api/export.xyz", "", nil); rec.Code != 200 {
		t.Fatalf("导出失败 %d", rec.Code)
	}
	out := filepath.Join(dir, "exports", "my-sovereign-pocket.xyz")
	st, err := os.Stat(out)
	if err != nil || (posixPermOnly() && st.Mode().Perm() != 0o600) {
		t.Fatalf("导出件应为 0600: %v %v", st, err)
	}
	if ds, _ := os.Stat(filepath.Dir(out)); posixPermOnly() && ds.Mode().Perm() != 0o700 {
		t.Errorf("导出目录应为 0700，得 %v", ds.Mode().Perm())
	}
}

// 子进程测试：真起 `app 0.0.0.0:0`，无 --lan 必须退出码 2 并说清原因（os.Exit 没法在进程内测）。
func TestSEC1RefuseHelper(t *testing.T) {
	mode := os.Getenv("XYZ_SEC1_HELPER")
	if mode == "" {
		t.Skip("仅作子进程使用")
	}
	args := []string{"xyz-hyper", "app", "0.0.0.0:0", t.TempDir()}
	switch mode {
	case "app":
		cmdApp(args)
	case "atlas":
		runLiveAtlasServer("0.0.0.0:0", false)
	case "heal":
		runHealingPortal("0.0.0.0:0", false, false)
	case "lan-no-token":
		cmdApp(append([]string{"xyz-hyper", "app", lanFlag}, args[2:]...))
	}
}

func TestBindNonLoopbackRefusedAtStartup(t *testing.T) {
	for _, mode := range []string{"app", "atlas", "heal", "lan-no-token"} {
		cmd := exec.Command(os.Args[0], "-test.run=^TestSEC1RefuseHelper$")
		cmd.Env = append(os.Environ(), "XYZ_SEC1_HELPER="+mode, lanTokenEnv+"=")
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		err := cmd.Run()
		ee, ok := err.(*exec.ExitError)
		if !ok || ee.ExitCode() != 2 || !strings.Contains(stderr.String(), "拒绝启动") {
			t.Errorf("%s：应退出码 2 并写“拒绝启动”，得 err=%v stderr=%q", mode, err, stderr.String())
		}
	}
}
