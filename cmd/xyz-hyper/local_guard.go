package main

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"fmt"
	"mime"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	core "github.com/zxx820102-create/xyz-kernel/kernel"
)

// 本机口令与绑定守卫（SEC1，F08/F05 的鉴权部分）。
//
// 规则一句话：默认只许绑回环地址；绑到别处必须显式 --lan 且自己用环境变量 XYZ_APP_TOKEN 设一个口令；
// 除静态清单外所有接口都要口令；会改状态的接口只收 POST。
//
// 网页同源取用：终端打印一条 http://127.0.0.1:端口/?token=口令 的链接，浏览器打开后服务端把口令
// 写进 HttpOnly + SameSite=Strict 的 cookie 并 303 跳回 /（口令不留在地址栏）。之后页面里的 fetch /
// EventSource 同源自动带 cookie。命令行用 Authorization: Bearer 或 X-XYZ-Token。
// 跨节点同步：先用 XYZ_SYNC_PEERS 指定可信源，对端地址写成 http://x:口令@主机:端口，Go 客户端会自动带 Basic 认证，口令取密码位。
const (
	lanFlag           = "--lan"
	lanTokenEnv       = "XYZ_APP_TOKEN"
	minTokenLen       = 12
	tokenCookiePrefix = "xyz_token_"
	tokenFileName     = "app-token"
)

func takeLanFlag(args []string) ([]string, bool) { return takeFlag(args, lanFlag) }

// takeFlag 把某个开关从参数里摘掉（保持位置参数的下标不变），返回是否出现。
func takeFlag(args []string, flag string) ([]string, bool) {
	out := make([]string, 0, len(args))
	seen := false
	for _, a := range args {
		if a == flag {
			seen = true
			continue
		}
		out = append(out, a)
	}
	return out, seen
}

// isLoopbackListen 判断监听地址是否只在本机：空主机、0.0.0.0、:: 都等于全网卡，不算回环。
func isLoopbackListen(listen string) bool {
	host, _, err := net.SplitHostPort(listen)
	if err != nil {
		return false
	}
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(strings.Trim(host, "[]"))
	return ip != nil && ip.IsLoopback()
}

// resolveBindAuth 决定能不能启动、用哪个口令。
// 回环：口令取 XYZ_APP_TOKEN（若设了）否则新生成；非回环：没有 --lan 拒绝，有 --lan 但没设够长的口令也拒绝。
func resolveBindAuth(listen string, lan bool, env func(string) string) (token string, err error) {
	raw := env(lanTokenEnv)
	set := strings.TrimSpace(raw)
	local := isLoopbackListen(listen)
	if !local && !lan {
		return "", fmt.Errorf("拒绝启动：%q 不是本机回环地址。局域网访问请显式加 %s 并设置 %s（至少 %d 个字符）", listen, lanFlag, lanTokenEnv, minTokenLen)
	}
	if local && raw == "" {
		return newLocalToken()
	}
	if utf8.RuneCountInString(set) < minTokenLen {
		return "", fmt.Errorf("拒绝启动：%s 需要至少 %d 个字符", lanTokenEnv, minTokenLen)
	}
	return set, nil
}

func newLocalToken() (string, error) {
	var b [24]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(b[:]), nil
}

// writeTokenFile 把口令写进 dir/app-token，权限 0600（已有文件也收紧）。
func writeTokenFile(dir, token string) (string, error) {
	if err := core.MkdirPrivate(dir); err != nil {
		return "", err
	}
	p := filepath.Join(dir, tokenFileName)
	// Create privately and replace the directory entry, never write through a previous link.
	if err := core.AtomicWriteFile(p, []byte(token+"\n"), 0o600); err != nil {
		return "", err
	}
	return p, nil
}

// guardLayer 套在口令守卫外面的一层，拿得到当次口令（app 和 heal 的 warmReturn 用）。
type guardLayer func(next http.Handler, token string) http.Handler

// serveGuarded 在已经占住的端口（claimListen）上生成口令、印链接、开始服务；失败直接退出。
func serveGuarded(name string, ln net.Listener, listen string, lan bool, tokenDir string, h http.Handler, outer ...guardLayer) {
	token, err := resolveBindAuth(listen, lan, os.Getenv)
	if err != nil {
		fmt.Fprintf(os.Stderr, "%s: %v\n", name, err)
		os.Exit(2)
	}
	userSet := strings.TrimSpace(os.Getenv(lanTokenEnv)) != ""
	if !userSet {
		p, wErr := rememberRunning(tokenDir, listen, token)
		if wErr != nil {
			fmt.Fprintf(os.Stderr, "%s: 写口令文件失败: %v\n", name, wErr)
			os.Exit(1)
		}
		fmt.Printf("本机口令已生成，写在 %s（权限 0600）。取用：cat %s\n", p, p)
		fmt.Printf("浏览器请打开：http://%s/?token=%s\n", listen, token)
	} else {
		fmt.Printf("使用环境变量 %s 里的口令。浏览器请打开：http://%s/?token=<你设的口令>\n", lanTokenEnv, listen)
	}
	if !isLoopbackListen(listen) {
		fmt.Printf("提示：已按 %s 绑定到非回环地址 %s，同网络的人凭口令即可访问；用完请关掉。\n", lanFlag, listen)
	}
	srv, lim := newProductionServer(ln, listen, h, token)
	for _, layer := range outer {
		srv.Handler = layer(srv.Handler, token)
	}
	if err := srv.Serve(lim); err != nil {
		fmt.Fprintf(os.Stderr, "%s error: %v\n", name, err)
		os.Exit(1)
	}
}

// newProductionServer 是 serveGuarded 监听之后的生产接线：名额取 connCap()（按 fd 软上限现算）。
// 抽成函数是为了让测试走同一条线，守住“生产名额没有悄悄退回固定数”（TT-03 三审条件 1，变异 MC）。
func newProductionServer(ln net.Listener, listen string, h http.Handler, token string) (*http.Server, net.Listener) {
	return newGuardedServer(ln, listen, h, token, connCap())
}

// newGuardedServer：生产与测试共用的唯一构造函数——口令守卫 + 加固的 http.Server + 连接上限监听器接成一套，
// 并把 ConnState / ConnContext 接到监听器的连接登记表上（满额时靠它找出可踢的连接）。
func newGuardedServer(ln net.Listener, listen string, h http.Handler, token string, n int) (*http.Server, net.Listener) {
	lim := newLimitListener(ln, n).(*limitListener)
	srv := newHardenedServer(listen, lim.trackBusy(guardWithToken(h, token)))
	srv.ConnContext = lim.connContext
	srv.ConnState = lim.connState
	return srv, lim
}

// guardWithToken 给整个 handler 套口令。只有 /manifest.json 免口令（静态清单）。
// 带 ?token= 的 GET / 校验后种 cookie 并跳回干净地址。
func guardWithToken(next http.Handler, token string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// 免口令只给读：带请求体的 POST 不能借这条路绕过口令占着连接慢慢读体。
		if r.URL.Path == "/manifest.json" && (r.Method == http.MethodGet || r.Method == http.MethodHead) {
			next.ServeHTTP(w, r)
			return
		}
		if r.Method == http.MethodGet && r.URL.Path == "/" {
			if q := r.URL.Query().Get("token"); q != "" && tokenEqual(q, token) {
				http.SetCookie(w, &http.Cookie{Name: tokenCookieName(r), Value: url.QueryEscape(token), Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode})
				http.Redirect(w, r, "/", http.StatusSeeOther)
				return
			}
		}
		if !requestHasToken(r, token) {
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(needTokenText))
			return
		}
		next.ServeHTTP(w, r)
	})
}

// 候选措辞，待主人定。命令行怎么带口令写在 docs/LOCAL-APP-SECURITY.md，不拿来为难打开网页的人。
const needTokenText = "需要口令才能打开。请用启动程序时终端里最新打印的那条带口令的链接。\n" +
	"A token is needed. Please use the latest link printed in the terminal when the program was started.\n"

func tokenEqual(a, b string) bool {
	return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}

// Cookies share a host across ports. Prefer the listening socket over the Host header.
func tokenCookieName(r *http.Request) string {
	addr := r.Host
	if local, ok := r.Context().Value(http.LocalAddrContextKey).(net.Addr); ok {
		addr = local.String()
	}
	_, port, err := net.SplitHostPort(addr)
	if err != nil || port == "" {
		port = "80"
		if r.TLS != nil {
			port = "443"
		}
	}
	return tokenCookiePrefix + port
}

func requestHasToken(r *http.Request, token string) bool {
	if h := r.Header.Get("Authorization"); strings.HasPrefix(h, "Bearer ") && tokenEqual(strings.TrimSpace(h[7:]), token) {
		return true
	}
	if v := r.Header.Get("X-XYZ-Token"); v != "" && tokenEqual(v, token) {
		return true
	}
	if c, err := r.Cookie(tokenCookieName(r)); err == nil && tokenEqual(c.Value, url.QueryEscape(token)) {
		return true
	}
	if _, pw, ok := r.BasicAuth(); ok && pw != "" && tokenEqual(pw, token) {
		return true
	}
	return false
}

// Headerless CLI/peer clients still authenticate. Reject conflicting browser signals
// independently, including duplicate fields, before dispatching a write.
func sameWriteOrigin(r *http.Request) bool {
	scheme := "http://"
	if r.TLS != nil {
		scheme = "https://"
	}
	origins := r.Header.Values("Origin")
	if len(origins) > 1 || (len(origins) == 1 && origins[0] != scheme+r.Host) {
		return false
	}
	sites := r.Header.Values("Sec-Fetch-Site")
	return len(sites) == 0 || (len(sites) == 1 && (sites[0] == "same-origin" || sites[0] == "none"))
}

func jsonContent(r *http.Request) bool {
	if len(r.Header.Values("Content-Type")) != 1 {
		return false
	}
	typ, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	return err == nil && typ == "application/json"
}

// All three services use this wrapper, including POSTs with no payload.
func onlyMethods(next http.Handler, table map[string]string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead && !sameWriteOrigin(r) {
			http.Error(w, "只允许同源写入", http.StatusForbidden)
			return
		}
		if want, ok := table[r.URL.Path]; ok && r.Method != want {
			w.Header().Set("Allow", want)
			http.Error(w, "此接口只接受 "+want, http.StatusMethodNotAllowed)
			return
		}
		if r.Method == http.MethodPost && !jsonContent(r) {
			http.Error(w, "请使用 application/json", http.StatusUnsupportedMediaType)
			return
		}
		if r.Method == http.MethodPost && !capBody(w, r, bodyLimit(r.URL.Path)) {
			return
		}
		next.ServeHTTP(w, r)
	})
}

const (
	connCapMin     = 128      // 名额下限
	connCapMax     = 1024     // 名额上限（实测 4096 时 1000 条/秒的洪水下反而比修前差，见 connCap 注释）
	fixedConns     = 1024     // 没有 fd 软上限可读时（Windows 等）用的固定名额
	maxWriteBody   = 64 << 10 // POST 请求体上限：64 KiB
	maxSyncBody    = 4 << 20  // /p2p/sync 要带整份节点状态，沿用 SyncHandler 自己的 4 MiB 上限
	hdrTimeout     = 5 * time.Second
	readTimeout    = 30 * time.Second
	idleTimeout    = 30 * time.Second // 空闲 keep-alive 最多挂 30 秒；满额时还会先踢最老的空闲连接
	maxHeaderBytes = 64 << 10

	// 名额满时，没进处理函数的连接（还在等请求头）至少挂了这么久才可被踢，免得误伤刚连上的正常请求。
	evictMinWait = 500 * time.Millisecond
)

// connCap 是同时在线的连接名额：取进程 fd 软上限的一半，夹在 [128, 1024]；读不出软上限（Windows 等）用固定 1024。
// 为什么不能是固定小数：名额满时，没进处理函数的连接要挂满 evictMinWait 才可被踢，所以不要口令的空连接洪水
// 只要每秒开的新连接超过 名额/evictMinWait，就能把名额一直占着（名额 128 时门槛约每秒 256 条，二审实测每秒 500 条时
// 正常请求只剩 11/40，比没有上限还差）。名额大了门槛同比抬高（1024 条≈每秒 2048 条）。
// 上限为什么是 1024 不是 4096：同一台机器、每秒 1000 条空连接，名额 1024 三次都是 40/40；名额 4096 只有 14–16/40，
// 比没有名额的修前（23–27/40）还差（名额越大，服务端同时挂着的连接越多，本机回环上建连越慢）。
// 为什么不能比 fd 上限还大：名额高过上限就退回 fd 耗尽，所以只取一半，另一半留给状态文件、日志、对外取数。
func connCap() int {
	if soft, ok := softFdLimit(); ok {
		return capFromSoft(soft)
	}
	return fixedConns
}

// newHardenedServer：三个本机服务共用。不设整体 WriteTimeout（SSE 要长连），
// 只在流式路由里用 relaxStreamDeadlines 单独放宽。
func newHardenedServer(listen string, h http.Handler) *http.Server {
	return &http.Server{
		Addr:              listen,
		Handler:           h,
		ReadHeaderTimeout: hdrTimeout,
		ReadTimeout:       readTimeout,
		IdleTimeout:       idleTimeout,
		MaxHeaderBytes:    maxHeaderBytes,
	}
}

// relaxStreamDeadlines 把当前这条连接的读写期限清零，给 SSE 这类长连接路由用。
// 不支持的 ResponseWriter（比如被中间件包过又没转发）静默跳过。
// 注：在 go1.27.3 上 ReadTimeout 本来就不掐已开始的流，这两行只是保险（红队变异 M5 实测等价），换 Go 版本时别删。
func relaxStreamDeadlines(w http.ResponseWriter) {
	rc := http.NewResponseController(w)
	_ = rc.SetReadDeadline(time.Time{})
	_ = rc.SetWriteDeadline(time.Time{})
}

// limitListener 限制同时在线的连接数（零依赖，channel 当信号量）。
//
// 满额时不能只拒新来的：128 条已完成请求、空闲挂着的 keep-alive 连接（免口令的 /manifest.json 就能造出来）
// 会把正常人锁在门外整整一个空闲超时。所以满额时先从登记表里踢一条再放新连接进来：
//  1. 先踢最老的空闲连接（http.Server.ConnState 报 StateIdle 的）；
//  2. 没有空闲的，再踢最老的“还没进处理函数”的连接（慢请求头攻击的半截连接），但至少要挂了 evictMinWait；
//  3. 正在处理函数里的连接（SSE 长流、正在写状态的请求）一律不踢；都没得踢才关掉新来的，不排队
//     （排队的话慢连接会按先来后到把正常请求挡在后面，实测 300 条慢连接时正常请求要等 2 秒以上）。
type limitListener struct {
	net.Listener
	sem           chan struct{}
	mu            sync.Mutex
	idle, waiting connQueue
}

func newLimitListener(l net.Listener, n int) net.Listener {
	return &limitListener{Listener: l, sem: make(chan struct{}, n)}
}

func (l *limitListener) Accept() (net.Conn, error) {
	for {
		c, err := l.Listener.Accept()
		if err != nil {
			return nil, err
		}
		lc := &limitConn{Conn: c, l: l}
		select {
		case l.sem <- struct{}{}:
			l.add(lc)
			return lc, nil
		default:
		}
		// 满了：先踢一条。Close 在 once 里同步释放名额，Accept 是唯一取名额的地方，所以释放后必然拿得到。
		if v := l.pickVictim(time.Now()); v != nil {
			_ = v.Close()
			select {
			case l.sem <- struct{}{}:
				l.add(lc)
				return lc, nil
			default:
			}
		}
		_ = c.Close()
	}
}

type limitConnKey struct{}

func (l *limitListener) connContext(ctx context.Context, c net.Conn) context.Context {
	if lc, ok := c.(*limitConn); ok {
		return context.WithValue(ctx, limitConnKey{}, lc)
	}
	return ctx
}

func (l *limitListener) connState(c net.Conn, s http.ConnState) {
	lc, ok := c.(*limitConn)
	if !ok {
		return
	}
	switch s {
	case http.StateNew, http.StateActive:
		l.setPhase(lc, phaseWaiting)
	case http.StateIdle:
		l.setPhase(lc, phaseIdle)
	case http.StateHijacked, http.StateClosed:
		lc.forget()
	}
}

// trackBusy 把“进了处理函数”标成不可踢，处理完回到等待态（随后 ConnState 会改成空闲）。
func (l *limitListener) trackBusy(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		lc, _ := r.Context().Value(limitConnKey{}).(*limitConn)
		if lc != nil {
			l.setPhase(lc, phaseBusy)
			defer l.setPhase(lc, phaseWaiting)
		}
		next.ServeHTTP(w, r)
	})
}

func (c *limitConn) forget() {
	c.l.mu.Lock()
	c.l.detach(c)
	c.l.mu.Unlock()
}

func (c *limitConn) Close() error {
	err := c.Conn.Close()
	c.once.Do(func() {
		c.forget()
		<-c.l.sem
	})
	return err
}
