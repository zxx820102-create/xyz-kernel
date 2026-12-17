package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/zxx820102-create/xyz-kernel/kernel/healing"
)

// TT-03：三个 HTTP 服务的超时、连接上限与请求体上限。

func TestSlowHeaderConnectionIsClosed(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := newHardenedServer(ln.Addr().String(), http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	go func() { _ = srv.Serve(ln) }()
	defer srv.Close()

	c, err := net.Dial("tcp", ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	// 半截请求头：永远不发空行。
	if _, err := c.Write([]byte("GET / HTTP/1.1\r\nHost: x\r\nX-Slow: ")); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	_ = c.SetReadDeadline(start.Add(6 * time.Second))
	_, rerr := io.Copy(io.Discard, c) // 服务端关连接 -> 返回 nil（EOF）；没关 -> 6 秒超时错误
	el := time.Since(start)
	if ne, ok := rerr.(net.Error); ok && ne.Timeout() {
		t.Fatalf("半截请求头的连接 6 秒后仍被服务端挂着（耗时 %v）", el)
	}
	t.Logf("服务端在 %v 关掉了半截请求头的连接", el)
}

func TestLimitListenerCapsConnections(t *testing.T) {
	raw, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ln := newLimitListener(raw, 2)
	defer ln.Close()
	got := make(chan net.Conn, 4)
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			got <- c
		}
	}()
	dial := func() net.Conn {
		c, err := net.Dial("tcp", raw.Addr().String())
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { c.Close() })
		return c
	}
	d1, d2 := dial(), dial()
	c1, c2 := <-got, <-got
	_ = d1
	_ = d2
	// 第 3 条：被服务端直接关掉（客户端读到 EOF），Accept 不会交出它。
	d3 := dial()
	_ = d3.SetReadDeadline(time.Now().Add(2 * time.Second))
	if _, err := d3.Read(make([]byte, 1)); err != io.EOF {
		t.Fatalf("超限的第 3 条连接应被服务端关闭（EOF），得到 %v", err)
	}
	select {
	case <-got:
		t.Fatal("第 3 条连接不该被交给上层")
	default:
	}
	_ = c1.Close()
	_ = c1.Close() // 重复 Close 只释放一次
	d4 := dial()
	select {
	case c4 := <-got:
		_ = c4.Close()
	case <-time.After(2 * time.Second):
		t.Fatal("关掉一条后新连接没有被放进来")
	}
	_ = d4
	_ = c2.Close()
}

func warmTestServer(t *testing.T) (*httptest.Server, string) {
	t.Helper()
	dir := t.TempDir()
	h, err := newWarmHumanAppHandler(dir)
	if err != nil {
		t.Fatal(err)
	}
	s := httptest.NewServer(h)
	t.Cleanup(s.Close)
	return s, filepath.Join(dir, "care_node_state.json")
}

func postJSON(t *testing.T, url string, body io.Reader) *http.Response {
	t.Helper()
	req, _ := http.NewRequest(http.MethodPost, url, body)
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { resp.Body.Close() })
	return resp
}

func TestPostBodyOver64KiBIs413AndStateUntouched(t *testing.T) {
	s, state := warmTestServer(t)
	// 新库不再自带演示愿，状态文件要先有第一条真愿才存在。
	if r := postJSON(t, s.URL+"/api/wish", strings.NewReader(`{"author":"x","text":"先放一条"}`)); r.StatusCode != http.StatusOK {
		t.Fatalf("放一条愿：%d", r.StatusCode)
	}
	before, err := os.ReadFile(state)
	if err != nil {
		t.Fatal(err)
	}
	big := `{"author":"x","text":"` + strings.Repeat("a", 65*1024) + `"}`
	if r := postJSON(t, s.URL+"/api/wish", strings.NewReader(big)); r.StatusCode != http.StatusRequestEntityTooLarge {
		t.Fatalf("65KiB 请求体：想要 413，得到 %d", r.StatusCode)
	}
	// 分块上传（没有 Content-Length）同样要 413。
	if r := postJSON(t, s.URL+"/api/wish", io.MultiReader(strings.NewReader(big))); r.StatusCode != http.StatusRequestEntityTooLarge {
		t.Fatalf("分块 65KiB：想要 413，得到 %d", r.StatusCode)
	}
	// 其它写接口同样受限。
	for _, p := range []string{"/api/offer", "/api/confirm", "/api/bounty/post", "/api/guild/verify", "/api/dm/send", "/api/sync-peer"} {
		if r := postJSON(t, s.URL+p, strings.NewReader(big)); r.StatusCode != http.StatusRequestEntityTooLarge {
			b, _ := io.ReadAll(r.Body)
			t.Fatalf("%s：想要 413，得到 %d %s", p, r.StatusCode, b)
		}
	}
	after, _ := os.ReadFile(state)
	if !bytes.Equal(before, after) {
		t.Fatalf("状态文件在被拒请求后变了：%d -> %d 字节", len(before), len(after))
	}
}

// 节点同步要带整份状态：100KiB 不能被 64KiB 的通用上限误杀，超过 4MiB 才 413。
func TestP2PSyncKeepsLargerBodyLimit(t *testing.T) {
	s, _ := warmTestServer(t)
	mid := `{"node_id":"peer","display_name":"` + strings.Repeat("a", 100*1024) + `"}`
	if r := postJSON(t, s.URL+"/p2p/sync", strings.NewReader(mid)); r.StatusCode == http.StatusRequestEntityTooLarge {
		t.Fatalf("/p2p/sync 100KiB 不该被 64KiB 上限误杀，得到 %d", r.StatusCode)
	}
	huge := `{"node_id":"peer","display_name":"` + strings.Repeat("a", 5<<20) + `"}`
	if r := postJSON(t, s.URL+"/p2p/sync", strings.NewReader(huge)); r.StatusCode != http.StatusRequestEntityTooLarge {
		t.Fatalf("/p2p/sync 5MiB：想要 413，得到 %d", r.StatusCode)
	}
}

func TestWishTextLimit2000Runes(t *testing.T) {
	s, _ := warmTestServer(t)
	wish := func(n int) int {
		return postJSON(t, s.URL+"/api/wish", strings.NewReader(`{"author":"测","text":"`+strings.Repeat("愿", n)+`"}`)).StatusCode
	}
	// 合并 HEAL1 后，暖应用的愿先过 healing 的 500 字上限（比 TT-03 的 2000 更严，两道都留）：
	// 500 字收，501 与 2001 字都得拒；2000 字的总上限仍由内核 PostWish 守（kernel/text_limit_test.go）。
	if c := wish(healing.MaxWishRunes); c != http.StatusOK {
		t.Fatalf("%d 个字的愿：想要 200，得到 %d", healing.MaxWishRunes, c)
	}
	for _, n := range []int{healing.MaxWishRunes + 1, 2001} {
		if c := wish(n); c != http.StatusBadRequest && c != http.StatusRequestEntityTooLarge {
			t.Fatalf("%d 个字的愿：想要 400/413，得到 %d", n, c)
		}
	}
	dm := func(n int) int {
		return postJSON(t, s.URL+"/api/dm/send", strings.NewReader(`{"text":"`+strings.Repeat("字", n)+`"}`)).StatusCode
	}
	if c := dm(2000); c != http.StatusOK {
		t.Fatalf("2000 字私信：想要 200，得到 %d", c)
	}
	if c := dm(2001); c != http.StatusBadRequest && c != http.StatusRequestEntityTooLarge {
		t.Fatalf("2001 字私信：想要 400/413，得到 %d", c)
	}
}

func TestOfferMessageLimit2000Runes(t *testing.T) {
	s, _ := warmTestServer(t)
	if r := postJSON(t, s.URL+"/api/wish", strings.NewReader(`{"author":"x","text":"先放一条"}`)); r.StatusCode != http.StatusOK {
		t.Fatalf("放一条愿：%d", r.StatusCode)
	}
	resp, err := http.Get(s.URL + "/api/state")
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	var st struct {
		Wishes []struct {
			ID string `json:"id"`
		} `json:"wishes"`
	}
	if err := json.Unmarshal(raw, &st); err != nil || len(st.Wishes) == 0 {
		t.Fatalf("没找到愿：%v %s", err, raw)
	}
	id := st.Wishes[0].ID
	offer := func(n int) int {
		return postJSON(t, s.URL+"/api/offer", strings.NewReader(`{"wish_id":"`+id+`","helper":"客","message":"`+strings.Repeat("帮", n)+`"}`)).StatusCode
	}
	if c := offer(2001); c != http.StatusBadRequest && c != http.StatusRequestEntityTooLarge {
		t.Fatalf("2001 字互助留言：想要 400/413，得到 %d", c)
	}
	if c := offer(2000); c != http.StatusOK {
		t.Fatalf("2000 字互助留言：想要 200，得到 %d", c)
	}
}

// SSE 路由要能活过 ReadTimeout：relaxStreamDeadlines 用 ResponseController 把读写期限放开。
func TestStreamSurvivesReadTimeout(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := newHardenedServer(ln.Addr().String(), http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		relaxStreamDeadlines(w)
		w.Header().Set("Content-Type", "text/event-stream")
		w.(http.Flusher).Flush()
		select {
		case <-r.Context().Done():
		case <-time.After(3 * time.Second):
			_, _ = w.Write([]byte("data: alive\n\n"))
		}
	}))
	srv.ReadTimeout = time.Second // 测试里把 30 秒缩成 1 秒
	go func() { _ = srv.Serve(ln) }()
	defer srv.Close()
	resp, err := http.Get("http://" + ln.Addr().String() + "/")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	if !strings.Contains(string(b), "alive") {
		t.Fatalf("流在 ReadTimeout 之后被掐断，没收到 alive：%q", b)
	}
}

// 没设 ReadHeaderTimeout 的 http 服务个数必须是 0：cmd 下不许再出现裸 ListenAndServe，
// 每个 http.Server{...} 字面量都要带 ReadHeaderTimeout。
func TestNoHTTPServerWithoutReadHeaderTimeout(t *testing.T) {
	files, _ := filepath.Glob("*.go")
	lit := regexp.MustCompile(`http\.Server\{[^}]*\}`)
	bad := 0
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		raw, _ := os.ReadFile(f)
		src := string(raw)
		if strings.Contains(src, "http.ListenAndServe(") {
			t.Errorf("%s 仍在用 http.ListenAndServe（零值服务器，没有任何超时）", f)
			bad++
		}
		for _, m := range lit.FindAllString(src, -1) {
			if !strings.Contains(m, "ReadHeaderTimeout") {
				t.Errorf("%s 有 http.Server 字面量没设 ReadHeaderTimeout：%s", f, m)
				bad++
			}
		}
	}
	t.Logf("没设 ReadHeaderTimeout 的 http 服务个数：%d", bad)
}

// ---- TT-03 红队退回 b：名额被空闲 keep-alive 占满不能把正常人锁在门外 ----

const guardTestToken = "tt03-test-token-0123456789"

// startGuardedForTest 走生产同一个构造函数 newGuardedServer，名额只开 n 条。
func startGuardedForTest(t *testing.T, n int, h http.Handler) string {
	t.Helper()
	raw, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv, ln := newGuardedServer(raw, raw.Addr().String(), h, guardTestToken, n)
	go func() { _ = srv.Serve(ln) }()
	t.Cleanup(func() { _ = srv.Close() })
	return raw.Addr().String()
}

var okHandler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
	_, _ = w.Write([]byte("ok"))
})

// idleKeepAlive 开 n 条原始连接，每条发一个完整的免口令请求并把回应（含正文）读完，然后挂着不动。
func idleKeepAlive(t *testing.T, addr string, n int) []net.Conn {
	t.Helper()
	var cs []net.Conn
	for i := 0; i < n; i++ {
		c, err := net.Dial("tcp", addr)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { c.Close() })
		_ = c.SetDeadline(time.Now().Add(3 * time.Second))
		if _, err := c.Write([]byte("GET /manifest.json HTTP/1.1\r\nHost: x\r\n\r\n")); err != nil {
			t.Fatal(err)
		}
		resp, err := http.ReadResponse(bufio.NewReader(c), nil)
		if err != nil {
			t.Fatalf("第 %d 条连接没拿到回应：%v", i, err)
		}
		_, _ = io.Copy(io.Discard, resp.Body)
		resp.Body.Close()
		_ = c.SetDeadline(time.Time{})
		cs = append(cs, c)
	}
	time.Sleep(150 * time.Millisecond) // 等服务端把这些连接记成空闲
	return cs
}

func tokenGet(t *testing.T, addr string) (int, time.Duration, error) {
	t.Helper()
	cl := &http.Client{Timeout: time.Second, Transport: &http.Transport{DisableKeepAlives: true}}
	req, _ := http.NewRequest(http.MethodGet, "http://"+addr+"/api/state", nil)
	req.Header.Set("Authorization", "Bearer "+guardTestToken)
	start := time.Now()
	resp, err := cl.Do(req)
	if err != nil {
		return 0, time.Since(start), err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)
	return resp.StatusCode, time.Since(start), nil
}

// 上限 N 条连接全是已完成请求的空闲 keep-alive：带口令的正常请求要在 1 秒内拿到 200。
func TestIdleKeepAliveDoesNotLockOutNewConnections(t *testing.T) {
	const n = 4
	addr := startGuardedForTest(t, n, okHandler)
	idleKeepAlive(t, addr, n)
	code, el, err := tokenGet(t, addr)
	if err != nil || code != http.StatusOK {
		t.Fatalf("名额被 %d 条空闲 keep-alive 占满后，正常请求没拿到 200：code=%d err=%v（%v）", n, code, err, el)
	}
	t.Logf("名额被占满后正常请求 %d，耗时 %v", code, el)
}

// 名额被半截请求头（慢请求头攻击）占满：正常请求同样要在 1 秒内拿到 200。
func TestSlowHeaderFloodDoesNotLockOutNewConnections(t *testing.T) {
	const n = 4
	addr := startGuardedForTest(t, n, okHandler)
	for i := 0; i < n; i++ {
		c, err := net.Dial("tcp", addr)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { c.Close() })
		_, _ = c.Write([]byte("GET / HTTP/1.1\r\nHost: x\r\nX-Slow: "))
	}
	time.Sleep(evictMinWait + 200*time.Millisecond)
	code, el, err := tokenGet(t, addr)
	if err != nil || code != http.StatusOK {
		t.Fatalf("名额被 %d 条半截请求头占满后，正常请求没拿到 200：code=%d err=%v（%v）", n, code, err, el)
	}
}

// 正在处理请求的连接（比如 SSE 长流）不能被踢：名额全被处理中的连接占着时，新连接照旧被拒。
func TestBusyConnectionsAreNeverEvicted(t *testing.T) {
	const n = 3
	release := make(chan struct{})
	started := make(chan struct{}, n)
	addr := startGuardedForTest(t, n, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		started <- struct{}{}
		<-release
		_, _ = w.Write([]byte("done"))
	}))
	t.Cleanup(func() { close(release) })
	errs := make(chan error, n)
	for i := 0; i < n; i++ {
		go func() {
			req, _ := http.NewRequest(http.MethodGet, "http://"+addr+"/api/slow", nil)
			req.Header.Set("Authorization", "Bearer "+guardTestToken)
			cl := &http.Client{Transport: &http.Transport{DisableKeepAlives: true}}
			resp, err := cl.Do(req)
			if err == nil {
				_, err = io.ReadAll(resp.Body)
				resp.Body.Close()
			}
			errs <- err
		}()
	}
	for i := 0; i < n; i++ {
		select {
		case <-started:
		case <-time.After(3 * time.Second):
			t.Fatal("处理中的连接没起来")
		}
	}
	time.Sleep(evictMinWait + 200*time.Millisecond)
	if code, _, err := tokenGet(t, addr); err == nil {
		t.Fatalf("名额全被处理中的连接占着，新连接不该被放进来，却拿到 %d", code)
	}
	release <- struct{}{} // 放一条走，确认其余仍在、没被误踢
	for i := 0; i < 1; i++ {
		if err := <-errs; err != nil {
			t.Fatalf("处理中的连接被误踢：%v", err)
		}
	}
}

// 30 秒 ReadTimeout：慢请求体（Content-Length 声称很长、只发几个字节）必须被服务端掐断。
func TestSlowBodyHitsReadTimeout(t *testing.T) {
	prod := newHardenedServer("x", okHandler)
	if prod.ReadTimeout <= 0 || prod.ReadTimeout > 30*time.Second {
		t.Fatalf("生产服务器的 ReadTimeout 要在 (0, 30s]，得到 %v", prod.ReadTimeout)
	}
	if prod.IdleTimeout <= 0 || prod.IdleTimeout > 30*time.Second {
		t.Fatalf("生产服务器的 IdleTimeout 要在 (0, 30s]，得到 %v", prod.IdleTimeout)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := newHardenedServer(ln.Addr().String(), onlyMethods(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("handled"))
	}), nil))
	srv.ReadTimeout = time.Second // 行为部分用缩短的副本，生产值由上面的断言守
	go func() { _ = srv.Serve(ln) }()
	defer srv.Close()
	c, err := net.Dial("tcp", ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	_, _ = c.Write([]byte("POST /api/wish HTTP/1.1\r\nHost: x\r\nContent-Type: application/json\r\nContent-Length: 1000\r\n\r\n{\"a\":"))
	start := time.Now()
	_ = c.SetReadDeadline(start.Add(5 * time.Second))
	b, rerr := io.ReadAll(c)
	if ne, ok := rerr.(net.Error); ok && ne.Timeout() {
		t.Fatalf("慢请求体 5 秒后连接仍被挂着（ReadTimeout 没生效）")
	}
	if strings.Contains(string(b), "handled") {
		t.Fatalf("残缺的请求体不该走到处理函数：%q", b)
	}
	t.Logf("服务端在 %v 掐断了慢请求体连接", time.Since(start))
}

// 免口令只给读：没口令的 POST /manifest.json 不能借免口令路径进到处理函数。
func TestManifestPostNeedsToken(t *testing.T) {
	addr := startGuardedForTest(t, 4, okHandler)
	resp := postJSON(t, "http://"+addr+"/manifest.json", strings.NewReader(`{"a":1}`))
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("没口令的 POST /manifest.json 应为 403，得到 %d", resp.StatusCode)
	}
	r2, err := http.Get("http://" + addr + "/manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	defer r2.Body.Close()
	if r2.StatusCode != http.StatusOK {
		t.Fatalf("GET /manifest.json 仍应免口令 200，得到 %d", r2.StatusCode)
	}
}

// ---- TT-03 第三轮：不停开空连接的洪水不能把正常请求挡在门外；先踢最老的空闲连接；名额按 fd 上限现算 ----

// 洪水：攻击端按固定速率不停开“连上什么都不发”的空连接（不需要口令）。
// 旧名额 128、保护期 500ms 时，门槛是 128/0.5s≈256 条/秒——超过它，每个刚满 500ms 的名额都会被下一条攻击连接抢走，
// 正常请求几乎碰不到空名额（二审实测每秒 500 条时 11/40）。这里取每秒 600 条（旧门槛的 2.3 倍）：
// 名额要大到能扛住它，正常请求成功率不低于 90%。名额从生产同一个函数 connCap() 取，测试里不写死。
func TestBareConnectionFloodDoesNotLockOutNormalRequests(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows 上短时间内开几千条本机连接会碰到临时端口限制；名额固定 1024，由 TestConnCapFollowsFdLimit 守")
	}
	if soft, ok := softFdLimit(); ok && soft < 2048 {
		t.Skipf("fd 软上限只有 %d：名额会落在下限 128，本测试要的是 fd 够用时的行为", soft)
	}
	const rate = 600
	addr := startGuardedForTest(t, connCap(), okHandler)
	stop := time.Now().Add(3 * time.Second)
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		start := time.Now()
		launched := 0
		var conns sync.WaitGroup
		for time.Now().Before(stop) {
			target := int(time.Since(start).Seconds() * rate)
			for ; launched < target; launched++ {
				conns.Add(1)
				go func() {
					defer conns.Done()
					c, err := net.DialTimeout("tcp", addr, time.Second)
					if err != nil {
						return
					}
					time.Sleep(800 * time.Millisecond) // 攻击端自己挂 0.8 秒再放，免得把本机 fd 撑爆
					c.Close()
				}()
			}
			time.Sleep(2 * time.Millisecond)
		}
		conns.Wait()
	}()
	time.Sleep(time.Second) // 让攻击先把名额占满并过了保护期
	total, ok := 0, 0
	for time.Now().Before(stop) {
		total++
		if code, _, err := tokenGet(t, addr); err == nil && code == http.StatusOK {
			ok++
		}
		time.Sleep(50 * time.Millisecond)
	}
	wg.Wait()
	t.Logf("名额 %d，每秒 %d 条空连接：正常请求 %d/%d 为 200", connCap(), rate, ok, total)
	if total < 10 || ok*10 < total*9 {
		t.Fatalf("空连接洪水下正常请求只有 %d/%d 成功（名额 %d，每秒 %d 条）", ok, total, connCap(), rate)
	}
}

// 满额时先踢最老的空闲连接（不是最新的、不是随便一条）；没有空闲的才踢挂满保护期的半截连接里最老的；处理中的不踢。
func TestPickVictimPrefersOldestIdle(t *testing.T) {
	now := time.Now()
	mk := func(l *limitListener, ph connPhase, age time.Duration) *limitConn {
		// 按各阶段的进入时间从早到晚造样，和锁内入队顺序一致。
		c := &limitConn{l: l}
		l.add(c)
		l.setPhase(c, ph)
		c.since = now.Add(-age)
		return c
	}
	// 空闲的优先，哪怕有更老的半截连接；空闲里挑最老的
	l := newLimitListener(nil, 8).(*limitListener)
	oldest := mk(l, phaseIdle, 3*time.Second)
	mk(l, phaseIdle, 2*time.Second)
	mk(l, phaseIdle, 1*time.Second)
	mk(l, phaseWaiting, 10*time.Second)
	mk(l, phaseBusy, 20*time.Second)
	if v := l.pickVictim(now); v != oldest {
		t.Fatalf("该踢最老的空闲连接（3s），踢了 %v", v)
	}
	if oldest.phase != phaseDetached || l.idle.head == oldest {
		t.Fatal("被选中的连接要从登记表里摘掉")
	}
	// 没有空闲的：只踢挂满 evictMinWait 的半截连接，里面挑最老的
	l = newLimitListener(nil, 8).(*limitListener)
	want := mk(l, phaseWaiting, evictMinWait+400*time.Millisecond)
	mk(l, phaseWaiting, evictMinWait+100*time.Millisecond)
	mk(l, phaseWaiting, evictMinWait/5)
	mk(l, phaseBusy, time.Minute)
	if v := l.pickVictim(now); v != want {
		t.Fatalf("该踢挂满保护期里最老的半截连接，踢了 %v", v)
	}
	// 只剩没挂满保护期的半截连接和处理中的：谁都不踢
	l = newLimitListener(nil, 8).(*limitListener)
	mk(l, phaseWaiting, evictMinWait/5)
	mk(l, phaseBusy, time.Minute)
	if v := l.pickVictim(now); v != nil {
		t.Fatalf("刚连上的和处理中的都不该被踢，踢了 %v", v)
	}
}

func TestCapFromSoft(t *testing.T) {
	for _, c := range []struct {
		soft uint64
		want int
	}{
		{0, 128}, {100, 128}, {256, 128}, {1024, 512}, {2048, 1024}, {4096, 1024}, {8192, 1024},
		{10240, 1024}, {1 << 40, 1024}, {^uint64(0), 1024},
	} {
		if got := capFromSoft(c.soft); got != c.want {
			t.Errorf("fd 软上限 %d：名额 %d，想要 %d", c.soft, got, c.want)
		}
	}
}

// 生产名额必须来自 fd 软上限（取一半，夹在 128–1024）；读不到（Windows 等）用固定 1024。
func TestConnCapFollowsFdLimit(t *testing.T) {
	want := fixedConns
	if soft, ok := softFdLimit(); ok {
		want = capFromSoft(soft)
	}
	if got := connCap(); got != want {
		t.Fatalf("connCap()=%d，按 fd 上限应为 %d", got, want)
	}
	if fixedConns != 1024 {
		t.Fatalf("固定名额应为 1024，现为 %d", fixedConns)
	}
}

// 生产接线：serveGuarded 监听后调用的 newProductionServer，名额必须等于 connCap()。
// 若有人把那一行改回传固定数（如 128），这条变红；洪水测试和 TestConnCapFollowsFdLimit 都直接调 connCap()，守不到这里。
func TestProductionServerCapEqualsConnCap(t *testing.T) {
	raw, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer raw.Close()
	srv, ln := newProductionServer(raw, raw.Addr().String(), okHandler, guardTestToken)
	if srv == nil {
		t.Fatal("newProductionServer 返回空 server")
	}
	lim, ok := ln.(*limitListener)
	if !ok {
		t.Fatalf("监听器类型 %T，应为 *limitListener", ln)
	}
	if got, want := cap(lim.sem), connCap(); got != want {
		t.Fatalf("生产名额 %d，应等于 connCap()=%d", got, want)
	}
	if srv.ConnState == nil || srv.ConnContext == nil {
		t.Fatal("生产 server 没接 ConnState/ConnContext（满额时踢人要靠它）")
	}
}

// serveGuarded 本身起不了真服务（会 os.Exit、读环境），所以再从源码守一道：它监听后必须走 newProductionServer，
// 不许直接调 newGuardedServer 传别的名额。
func TestServeGuardedUsesProductionServer(t *testing.T) {
	b, err := os.ReadFile("local_guard.go")
	if err != nil {
		t.Fatal(err)
	}
	src := strings.ReplaceAll(string(b), "\r\n", "\n") // 兼容 Windows 检出的 CRLF
	i := strings.Index(src, "func serveGuarded(")
	if i < 0 {
		t.Fatal("找不到 serveGuarded")
	}
	body := src[i:]
	if j := strings.Index(body, "\n}\n"); j > 0 {
		body = body[:j]
	}
	if !strings.Contains(body, "newProductionServer(") {
		t.Fatal("serveGuarded 没走 newProductionServer")
	}
	if strings.Contains(body, "newGuardedServer(") || strings.Contains(body, "newLimitListener(") {
		t.Fatal("serveGuarded 里不许直接构造限额监听器，名额必须经 newProductionServer 取 connCap()")
	}
}
