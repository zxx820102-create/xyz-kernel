package main

import (
	"bufio"
	"bytes"
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// 子进程入口：真跑一遍 `xyz-hyper app …`，由 TestWarmReturnAfterRestart 启动，到点被它关掉。
func TestWarmReturnAppHelper(t *testing.T) {
	args := os.Getenv("XYZ_TEST_APP_ARGS")
	if args == "" {
		return
	}
	cmdApp(append([]string{"xyz-hyper", "app"}, strings.Split(args, "\n")...))
}

// startWarmApp 起一个真的 app 进程，返回它打印的登录链接和关掉它的函数。
func startWarmApp(t *testing.T, args ...string) (string, func()) {
	t.Helper()
	cmd := exec.Command(os.Args[0], "-test.run=^TestWarmReturnAppHelper$")
	cmd.Env = append(os.Environ(), "XYZ_TEST_APP_ARGS="+strings.Join(args, "\n"), lanTokenEnv+"=")
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	stop := func() { _ = cmd.Process.Kill(); _ = cmd.Wait() }
	t.Cleanup(stop)
	link := ""
	for sc := bufio.NewScanner(out); link == "" && sc.Scan(); {
		if i := strings.Index(sc.Text(), "http://"); i >= 0 && strings.Contains(sc.Text(), "/?token=") {
			link = sc.Text()[i:]
		}
	}
	if link == "" {
		t.Fatal("app 没有打印登录链接")
	}
	addr := strings.TrimPrefix(link[:strings.Index(link, "/?token=")], "http://")
	for i := 0; i < 100; i++ {
		if c, err := net.Dial("tcp", addr); err == nil {
			_ = c.Close()
			return link, stop
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("app 没有开始监听")
	return "", nil
}

// visit 打开一个地址，不跟跳转；cookies 是浏览器此刻手里有的。
func visit(t *testing.T, target string, cookies []*http.Cookie) (int, []*http.Cookie) {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, target, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range cookies {
		req.AddCookie(c)
	}
	res, err := http.DefaultTransport.RoundTrip(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	return res.StatusCode, res.Cookies()
}

// closeBrowser：浏览器关掉后只剩有期限的 cookie，会话 cookie 全没了。
func closeBrowser(cookies []*http.Cookie) []*http.Cookie {
	var kept []*http.Cookie
	for _, c := range cookies {
		if c.MaxAge > 0 {
			kept = append(kept, c)
		}
	}
	return kept
}

func TestWarmReturnAfterRestart(t *testing.T) {
	free, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := free.Addr().String()
	_ = free.Close()
	dir, home := t.TempDir(), "http://"+addr+"/"

	first, stop := startWarmApp(t, addr, dir)
	code, cookies := visit(t, first, nil)
	if code != http.StatusSeeOther {
		t.Fatalf("登录链接应 303，得 %d", code)
	}
	stop()

	second, stop := startWarmApp(t, addr, dir)
	if first == second {
		t.Fatal("口令应照旧每次启动换新")
	}
	back := closeBrowser(cookies)
	for _, target := range []string{home, first, home + "api/state"} {
		if code, _ := visit(t, target, back); code != http.StatusOK {
			t.Errorf("关浏览器、重启程序后回到 %s 应 200，得 %d", strings.SplitN(target, "?", 2)[0], code)
		}
	}
	for _, c := range back {
		if !c.HttpOnly || c.SameSite != http.SameSiteStrictMode {
			t.Errorf("回访凭证应 HttpOnly + SameSite=Strict：%s", c.Name)
		}
	}
	// 没登录过的浏览器、昨天泄出去的旧链接、猜的凭证，一律进不来，也拿不到新凭证。
	fake := []*http.Cookie{{Name: returnCookiePrefix + addr[strings.LastIndex(addr, ":")+1:], Value: "guess"}}
	for _, target := range []string{home, first, home + "api/state", home + "api/export.xyz"} {
		for _, jar := range [][]*http.Cookie{nil, fake} {
			if code, got := visit(t, target, jar); code != http.StatusForbidden || len(got) != 0 {
				t.Errorf("没有口令打开 %s 应 403 且不发 cookie，得 %d / %d 个", strings.SplitN(target, "?", 2)[0], code, len(got))
			}
		}
	}
	stop()

	_, stop = startWarmApp(t, addr, dir, forgetFlag)
	defer stop()
	if code, _ := visit(t, home, back); code != http.StatusForbidden {
		t.Errorf("%s 之后旧浏览器应重新登录，得 %d", forgetFlag, code)
	}
}

const warmReturnAddr = "127.0.0.1:8788"

// returnStack 按生产的次序把真的 app、口令守卫和回访层叠起来，时钟由测试拨。
func returnStack(t *testing.T, listen, dir, userToken string, now func() time.Time) http.Handler {
	t.Helper()
	layers, err := warmReturn(listen, dir, userToken, false, now)
	if err != nil {
		t.Fatal(err)
	}
	h, err := newWarmHumanAppHandler(dir)
	if err != nil {
		t.Fatal(err)
	}
	h = guardWithToken(h, userToken)
	for _, layer := range layers {
		h = layer(h, userToken)
	}
	return h
}

func openHome(h http.Handler, query string, cookies []*http.Cookie) (*httptest.ResponseRecorder, []*http.Cookie) {
	req := httptest.NewRequest(http.MethodGet, "http://"+warmReturnAddr+"/"+query, nil)
	for _, c := range cookies {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec, closeBrowser(rec.Result().Cookies())
}

// 局域网模式不接回访这一层；自己设的口令换掉后，旧凭证跟着作废。
func TestWarmReturnKeepsLANAndUserToken(t *testing.T) {
	const token = "user-chosen-token-1"
	dir := t.TempDir()
	local := returnStack(t, warmReturnAddr, dir, token, time.Now)
	_, pass := openHome(local, "?token="+token, nil)
	if rec, _ := openHome(local, "", pass); rec.Code != http.StatusOK || rec.Header().Get(returnHeader) == "" {
		t.Fatalf("本机模式凭回访凭证应能进，并告诉页面能直接回来，得 %d", rec.Code)
	}
	for _, listen := range []string{"0.0.0.0:8788", ":8788", "[::]:8788", "192.168.1.8:8788"} {
		h := returnStack(t, listen, dir, token, time.Now)
		if rec, _ := openHome(h, "", pass); rec.Code != http.StatusForbidden || rec.Header().Get(returnHeader) != "" {
			t.Errorf("%s 不该认回访凭证，得 %d", listen, rec.Code)
		}
		if _, got := openHome(h, "?token="+token, nil); len(got) != 0 {
			t.Errorf("%s 不该发长期 cookie", listen)
		}
	}
	if rec, _ := openHome(returnStack(t, warmReturnAddr, dir, "user-chosen-token-2", time.Now), "", pass); rec.Code != http.StatusForbidden {
		t.Errorf("换了自己设的口令，旧凭证应作废，得 %d", rec.Code)
	}
	if st, err := os.Stat(filepath.Join(dir, "return", "healing.key")); err != nil || posixPermOnly() && st.Mode().Perm() != 0o600 {
		t.Fatalf("回访钥匙应只有本人可读：%v", err)
	}
}

// 期限写死成 30 天来比：服务端自己核对，不靠浏览器丢 cookie；常来的人每次打开首页都续满。
func TestWarmReturnExpiresOnServer(t *testing.T) {
	const token, day = "user-chosen-token-1", 24 * time.Hour
	start := time.Unix(1_800_000_000, 0)
	now := start
	h := returnStack(t, warmReturnAddr, t.TempDir(), token, func() time.Time { return now })
	_, first := openHome(h, "?token="+token, nil)
	if len(first) != 1 || first[0].MaxAge != 30*24*3600 {
		t.Fatalf("浏览器那头的期限也应是 30 天：%+v", first)
	}
	now = start.Add(29 * day)
	rec, renewed := openHome(h, "", first)
	if rec.Code != http.StatusOK || len(renewed) != 1 {
		t.Fatalf("第 29 天应能进并续期，得 %d", rec.Code)
	}
	now = start.Add(30*day + time.Second)
	if rec, got := openHome(h, "", first); rec.Code != http.StatusForbidden || len(got) != 0 {
		t.Errorf("过了 30 天的凭证应被拒且不续发，得 %d / %d 个", rec.Code, len(got))
	}
	if rec, _ := openHome(h, "", renewed); rec.Code != http.StatusOK {
		t.Errorf("中间来过的人不该受影响，得 %d", rec.Code)
	}
	now = start.Add(-time.Minute)
	if rec, _ := openHome(h, "", first); rec.Code != http.StatusOK {
		t.Errorf("时钟往回对了一分钟，刚登录的人不该被赶出去，得 %d", rec.Code)
	}
	now = start.Add(-10 * 365 * day)
	if rec, _ := openHome(h, "", first); rec.Code != http.StatusForbidden {
		t.Errorf("时钟错了十年时发的凭证应被拒，得 %d", rec.Code)
	}
	now = start.Add(30*day + time.Second)
	_, sig, _ := strings.Cut(first[0].Value, ".")
	forged := *first[0]
	forged.Value = strconv.FormatInt(now.Add(day).Unix(), 10) + "." + sig
	if rec, _ := openHome(h, "", []*http.Cookie{&forged}); rec.Code != http.StatusForbidden {
		t.Errorf("自己改了到期时间的凭证应被拒，得 %d", rec.Code)
	}
}

// 凭证只代替口令，不代替同源检查：别的网页拿着浏览器的 cookie 也写不进来。
func TestWarmReturnKeepsOriginCheck(t *testing.T) {
	const token = "user-chosen-token-1"
	h := returnStack(t, warmReturnAddr, t.TempDir(), token, time.Now)
	_, pass := openHome(h, "?token="+token, nil)
	for _, tc := range []struct {
		origin, site string
		want         int
	}{
		{"http://" + warmReturnAddr, "same-origin", http.StatusOK},
		{"http://127.0.0.1:9999", "", http.StatusForbidden},
		{"", "same-site", http.StatusForbidden},
	} {
		hdr := map[string]string{"Cookie": pass[0].Name + "=" + pass[0].Value}
		if tc.origin != "" {
			hdr["Origin"] = tc.origin
		}
		if tc.site != "" {
			hdr["Sec-Fetch-Site"] = tc.site
		}
		if rec := do(h, http.MethodPost, "http://"+warmReturnAddr+"/api/wish", `{"text":"x"}`, hdr); rec.Code != tc.want {
			t.Errorf("来源 %q / %q 许愿应 %d，得 %d", tc.origin, tc.site, tc.want, rec.Code)
		}
	}
}

// 自己设了口令时，--forget-browsers 管不到还开着的浏览器：真程序必须拒绝启动并说该换哪个。
func TestForgetBrowsersRefusedWithUserToken(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestWarmReturnAppHelper$")
	cmd.Env = append(os.Environ(), "XYZ_TEST_APP_ARGS="+strings.Join([]string{"127.0.0.1:0", t.TempDir(), forgetFlag}, "\n"), lanTokenEnv+"=user-chosen-token-1")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err == nil || cmd.ProcessState.ExitCode() != 1 || !strings.Contains(stderr.String(), "请把 "+lanTokenEnv+" 换成新的口令") {
		t.Errorf("应退出码 1 并请人换掉 %s：err=%v stderr=%q", lanTokenEnv, err, stderr.String())
	}
	if own := warmReturnNotice(warmReturnAddr, "user-chosen-token-1"); strings.Contains(own, forgetFlag) || !strings.Contains(own, lanTokenEnv) {
		t.Errorf("自己设了口令的人，终端不该教一个会被拒绝的办法：%q", own)
	}
}
