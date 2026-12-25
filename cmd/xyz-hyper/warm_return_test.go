package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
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
		if !c.HttpOnly || c.SameSite != http.SameSiteStrictMode || c.MaxAge > int(returnMaxAge.Seconds()) {
			t.Errorf("回访凭证应 HttpOnly + SameSite=Strict 且有期限：%s", c.Name)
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

// 局域网模式不接回访这一层；自己设的口令换掉后，旧凭证跟着作废。
func TestWarmReturnKeepsLANAndUserToken(t *testing.T) {
	dir := t.TempDir()
	const local, token = "127.0.0.1:8788", "user-chosen-token-1"
	stack := func(listen, userToken string) http.Handler {
		layers, err := warmReturn(listen, dir, userToken, false)
		if err != nil {
			t.Fatal(err)
		}
		h := guardWithToken(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}), userToken)
		for _, layer := range layers {
			h = layer(h, userToken)
		}
		return h
	}
	open := func(h http.Handler, target string, cookies []*http.Cookie) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, "http://"+local+target, nil)
		for _, c := range cookies {
			req.AddCookie(c)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}
	pass := closeBrowser(open(stack(local, token), "/?token="+token, nil).Result().Cookies())
	if rec := open(stack(local, token), "/", pass); rec.Code != http.StatusOK || rec.Header().Get(returnHeader) == "" {
		t.Fatalf("本机模式凭回访凭证应能进，得 %d", rec.Code)
	}
	for _, listen := range []string{"0.0.0.0:8788", ":8788", "[::]:8788", "192.168.1.8:8788"} {
		h := stack(listen, token)
		if rec := open(h, "/", pass); rec.Code != http.StatusForbidden {
			t.Errorf("%s 不该认回访凭证，得 %d", listen, rec.Code)
		}
		if got := closeBrowser(open(h, "/?token="+token, nil).Result().Cookies()); len(got) != 0 {
			t.Errorf("%s 不该发长期 cookie", listen)
		}
	}
	if rec := open(stack(local, "user-chosen-token-2"), "/", pass); rec.Code != http.StatusForbidden {
		t.Errorf("换了自己设的口令，旧凭证应作废，得 %d", rec.Code)
	}
	if st, err := os.Stat(filepath.Join(dir, "return", "healing.key")); err != nil || posixPermOnly() && st.Mode().Perm() != 0o600 {
		t.Fatalf("回访钥匙应只有本人可读：%v", err)
	}
}

// 用极小的假 DOM 真跑页面里的脚本：喂什么状态，就看它在「我的愿」和下面的列表里各写了什么。
const warmPageProbe = `
const vm = require('node:vm'), input = JSON.parse(require('node:fs').readFileSync(0, 'utf8')), byId = {};
const node = () => ({ children: [], className: '', textContent: '', style: {},
  appendChild(c) { this.children.push(c); return c; }, replaceChildren() { this.children = []; },
  querySelector(sel) { return this.children.find(c => (' ' + c.className + ' ').includes(' ' + sel.slice(1) + ' ')) || null; },
  insertBefore(c, at) { this.children = this.children.filter(x => x !== c); this.children.splice(at ? this.children.indexOf(at) : this.children.length, 0, c); },
  setAttribute() {}, scrollIntoView() {} });
const text = n => [n.textContent, ...n.children.map(text)].filter(Boolean).join('\n');
const env = { location: { hostname: '127.0.0.1', origin: 'http://127.0.0.1:8788' },
  localStorage: { getItem: k => input.owned.includes(k) ? 'x' : null }, fetch: () => new Promise(() => {}),
  document: { createElement: node, getElementById: id => byId[id] = byId[id] || node() } };
vm.runInNewContext(input.page.split('<script>')[1].split('</script>')[0], env);
env.renderWishes(input.state);
const out = { mine: byId.myWishes.children.map(text), others: byId.wishList.children.map(text) };
env.sayPlaced(true); out.back = text(byId.wishPlaced);
env.sayPlaced(false); out.link = text(byId.wishPlaced);
process.stdout.write(JSON.stringify(out));`

func TestWarmPageTellsWisherWhereThingsStand(t *testing.T) {
	if mine := strings.Index(warmHumanAppHTML, `id="myWishes"`); mine < 0 || mine > strings.Index(warmHumanAppHTML, `id="wishText"`) {
		t.Error("自己的愿应排在写愿框上面，回来第一眼看到")
	}
	if !strings.Contains(warmHumanAppHTML, "r.headers.get('"+returnHeader+"')") || !strings.Contains(warmHumanAppHTML, "onvisibilitychange") {
		t.Error("页面应按服务器给的回访标记说怎么回来，并在切回来时重新取状态")
	}
	bin, err := exec.LookPath("node")
	if err != nil {
		t.Skip("跑页面脚本需要 node")
	}
	wish := func(id, author, status, name, msg string) map[string]any {
		return map[string]any{"id": id, "author_id": author, "text": "愿" + id, "status": status, "offer_name": name, "offer_message": msg}
	}
	input, err := json.Marshal(map[string]any{
		"page": warmHumanAppHTML, "owned": []string{"warm-owner:a", "warm-owner:b", "warm-owner:d"},
		"state": map[string]any{"node_id": "me", "wishes": []any{
			wish("a", "me", "open", "", ""), wish("b", "me", "offered", "阿禾", "撑不住也没关系"),
			wish("c", "me", "open", "", ""), wish("d", "me", "confirmed", "阿禾", "我在"), wish("e", "friend", "offered", "小周", "加油"),
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(bin, "-e", warmPageProbe)
	cmd.Stdin, cmd.Stderr = bytes.NewReader(input), os.Stderr
	raw, err := cmd.Output()
	if err != nil {
		t.Fatalf("页面脚本跑不通：%v", err)
	}
	var got struct {
		Mine, Others []string
		Back, Link   string
	}
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	const yes, no = "有人回应了你的愿", "你的愿还没有人回应"
	if len(got.Mine) != 2 || !strings.Contains(got.Mine[0], yes) || !strings.Contains(got.Mine[0], "来自 阿禾 的回应：撑不住也没关系") ||
		!strings.Contains(got.Mine[1], no) || !strings.Contains(got.Mine[1], "愿a") || strings.Contains(got.Mine[1], "的回应") {
		t.Errorf("我的愿应先列有回应的并写出原话，再如实写还没有人回应：%q", got.Mine)
	}
	if rest := strings.Join(got.Others, "\n"); len(got.Others) != 3 || strings.Contains(rest, yes) || strings.Contains(rest, no) {
		t.Errorf("别人的愿、不是这个浏览器许的愿、已了结的愿不该冒充「我的愿」：%q", got.Others)
	}
	const seen = "目前只有能打开这台电脑链接的人看得到"
	if !strings.Contains(got.Back, "放好了") || !strings.Contains(got.Back, seen) || !strings.Contains(got.Back, "http://127.0.0.1:8788/") {
		t.Errorf("许完愿应说清放好了、谁看得到、回哪里看：%q", got.Back)
	}
	if !strings.Contains(got.Link, seen) || !strings.Contains(got.Link, "留好") || strings.Contains(got.Link, "http://") {
		t.Errorf("浏览器不会被记住时（局域网），不能说直接打开地址就行：%q", got.Link)
	}
}
