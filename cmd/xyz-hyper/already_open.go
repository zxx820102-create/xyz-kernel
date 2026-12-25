package main

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// 没关又开一次：先占住端口，再开数据、换口令、印链接。占不到就不印打不开的链接，
// 也不去动正在运行的那个程序的口令文件和数据。
//
// 是不是「我们自己已经开着」，要对方证明，不靠它回什么状态码，也绝不先把口令递过去：
// 我们出一个随机数，对方用同一个数据目录里只有本人可读的回访钥匙签回来。签的内容里有它自己这头的
// 地址和端口，所以冒充者把随机数转给开在别处的真程序，拿回来的签名也对不上。
// 口令对不对也在签名里比，不在网上传。认不出来的，一律当别的程序，不给链接。
// 应答放在响应头里，没口令的照旧 403，没有多开免口令的接口。
const (
	whoHeader   = "X-XYZ-Who"   // 我们出的随机数
	proofHeader = "X-XYZ-Proof" // 对方的签名：先是「同一个数据目录」，再是「口令也是这一个」
	nonceLen    = 64            // 32 字节的十六进制
)

// 候选措辞，待主人定。
const (
	alreadyOpenText = "已经开着了，不用再开一次。浏览器请打开：%[1]s\n" +
		"想关掉重开：到原来那个终端窗口按 Ctrl+C，再运行这条命令。\n" +
		"It is already running. Open this in your browser: %[1]s\n" +
		"To restart it, press Ctrl+C in the original terminal window, then run this command again.\n"
	useOldLinkText = "已经开着了，不用再开一次。请用原来那个终端窗口里的链接。想关掉重开：到那个窗口按 Ctrl+C，再运行这条命令。\n" +
		"It is already running. Use the link in the original terminal window. To restart it, press Ctrl+C there, then run this command again.\n"
	notForgottenText = "没有执行 " + forgetFlag + "：程序还开着（%[1]s），登录过的浏览器照样进得来。\n" +
		"先到原来那个终端窗口按 Ctrl+C 关掉它，再运行这条命令。\n" +
		forgetFlag + " was not carried out: the program is still running at %[1]s and signed-in browsers still work. Press Ctrl+C in its terminal window first, then run this command again.\n"
	portTakenText = "没有打开：%[1]s 被别的程序占着，它没能证明自己是你之前开的那个。先别在浏览器里打开这个地址。\n" +
		"如果就是你开的（比如用了 " + lanFlag + "，或者换过数据文件夹），到那个窗口按 Ctrl+C 再试。刚用浏览器打开过这个地址的：关掉那个程序后，加 " + forgetFlag + " 启动，让旧的登录作废（自己设了口令的，换一个口令）。想另开一个：在命令后面写别的端口，例如 xyz-hyper %[2]s %[3]s\n" +
		"Not started: another program is using %[1]s and could not prove it is the one you opened earlier. Do not open that address in your browser for now.\n" +
		"If it is yours (for example started with " + lanFlag + " or another data folder), press Ctrl+C in its window and try again. If you have just opened that address in a browser, close that program and start with " + forgetFlag + " so old sign-ins stop working (or change your own token). Or use another port: xyz-hyper %[2]s %[3]s\n"
)

// claimListen 检查绑定规则并占住端口；做不到就说清楚并退出。
func claimListen(name, listen string, lan, forget bool, tokenDir string) net.Listener {
	if _, err := resolveBindAuth(listen, lan, os.Getenv); err != nil {
		fmt.Fprintf(os.Stderr, "%s: %v\n", name, err)
		os.Exit(2)
	}
	ln, err := net.Listen("tcp", listen)
	if err == nil {
		return ln
	}
	reachable, ours, link := whoIsThere(listen, tokenDir)
	switch {
	case !reachable:
		fmt.Fprintf(os.Stderr, "没有打开 / Not started: %v\n", err)
	case !ours:
		host, port, _ := net.SplitHostPort(listen)
		n, _ := strconv.Atoi(port)
		fmt.Fprintf(os.Stderr, portTakenText, listen, strings.TrimPrefix(name, "warm "), net.JoinHostPort(host, strconv.Itoa(n+10)))
	case forget:
		fmt.Fprintf(os.Stderr, notForgottenText, listen)
	case link == "":
		fmt.Print(useOldLinkText)
		os.Exit(0)
	default:
		fmt.Printf(alreadyOpenText, link)
		os.Exit(0)
	}
	os.Exit(1)
	return nil
}

func runningProof(key [32]byte, addr, nonce, token string) string {
	mac := hmac.New(sha256.New, key[:])
	mac.Write([]byte("xyz-running/v1\x00" + addr + "\x00" + nonce + "\x00" + token))
	return hex.EncodeToString(mac.Sum(nil))
}

// answerWho 应答「占着端口的是谁」。地址取这条连接实际连到的那一头，不信请求里写的。
// 只答用本机地址来问的：换了域名指到本机的网页，可以反复问同一个数，把答案当指纹认人。
func answerWho(w http.ResponseWriter, r *http.Request, key [32]byte, token string) {
	nonce := r.Header.Get(whoHeader)
	addr, ok := r.Context().Value(http.LocalAddrContextKey).(net.Addr)
	if ok && len(nonce) == nonceLen && isLoopbackListen(r.Host) {
		w.Header().Set(proofHeader, runningProof(key, addr.String(), nonce, "")+" "+runningProof(key, addr.String(), nonce, token))
	}
}

// whoIsThere 问占着端口的是谁。link 只在证明了是自己人、且存着的口令就是它此刻用的那个时才有。
// 先等它回话再读钥匙：两个几乎同时开时，先占到端口的那个可能还在开数据，它回话时钥匙和口令都已写好。
func whoIsThere(listen, tokenDir string) (reachable, ours bool, link string) {
	addr := ""
	dial := func(ctx context.Context, network, target string) (net.Conn, error) {
		c, err := (&net.Dialer{Timeout: 5 * time.Second}).DialContext(ctx, network, target)
		if err == nil {
			addr = c.RemoteAddr().String()
		}
		return c, err
	}
	var raw [nonceLen / 2]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return false, false, ""
	}
	nonce := hex.EncodeToString(raw[:])
	req, err := http.NewRequest(http.MethodGet, "http://"+listen+"/healthz", nil)
	if err != nil {
		return false, false, ""
	}
	req.Header.Set(whoHeader, nonce)
	res, err := (&http.Transport{DialContext: dial, DisableKeepAlives: true, ResponseHeaderTimeout: 5 * time.Second}).RoundTrip(req)
	if err != nil {
		return addr != "", false, ""
	}
	_ = res.Body.Close()
	same, withToken, _ := strings.Cut(res.Header.Get(proofHeader), " ")
	if tokenDir == "" {
		return true, false, ""
	}
	key, err := readHealingKey(filepath.Join(returnKeyDir(tokenDir), "healing.key"))
	if err != nil || !tokenEqual(same, runningProof(key, addr, nonce, "")) {
		return true, false, ""
	}
	saved, _ := os.ReadFile(filepath.Join(tokenDir, tokenFileName))
	if token := strings.TrimSpace(string(saved)); token != "" && tokenEqual(withToken, runningProof(key, addr, nonce, token)) {
		link = "http://" + listen + "/?token=" + token
	}
	return true, true, link
}
