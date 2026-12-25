package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// 回来的路：许愿的人第二天用同一个浏览器打开同一个地址，还能看到自己的愿。
//
// 口令照旧每次启动换新，旧链接照旧作废。多出来的只有一张「回访凭证」：用当次链接登录成功的浏览器，
// 会收到一个 HttpOnly + SameSite=Strict 的长期 cookie，下次凭它进门，不用再翻终端。
//   - 只在回环监听时发、时认。--lan 模式不接这一层，行为与从前一样。
//   - 凭证由数据目录里只有本人可读的随机钥匙算出（建、读、权限检查都沿用 localHealingKey）。
//   - 凭证里写着到期时间并签了名，由服务端核对：过期、改过日期的都不认。每次打开首页续满 30 天。
//     cookie 会发给同一主机名的别的端口，所以不能指望浏览器替我们过期。
//   - 自己设了 XYZ_APP_TOKEN 的，口令也算进去：换口令，旧凭证一起作废。
//   - --forget-browsers 换新钥匙，所有登录过的浏览器都要重新用链接登录。自己设了口令时它管不到
//     还没关的浏览器手里的口令 cookie，所以拒绝启动，请人直接换口令。
const (
	forgetFlag         = "--forget-browsers"
	returnCookiePrefix = "xyz_return_"
	returnMaxAge       = 30 * 24 * time.Hour
	clockSlack         = 24 * time.Hour  // 电脑对时会往回拨一点；比这更远的，是时钟错得厉害时发的，不认
	returnHeader       = "X-Warm-Return" // 告诉页面「这个浏览器下次能直接回来」，好把话说准
)

// 候选措辞，待主人定。
const (
	warmReturnHint = "第一次请用下面的链接登录；之后同一个浏览器直接打开 http://%[1]s/ 就能回来（程序要开着；30 天没来过要重新登录）。\n" +
		"想让登录过的浏览器都重新登录：停下程序，%[2]s。\n" +
		"Sign in with the link below the first time; after that the same browser can just open http://%[1]s/ (while this program runs; it signs out after 30 days without a visit). To make every browser sign in again, stop the program and %[3]s.\n"
	warmForgetRefused = "你自己设了 %[1]s，只加 %[2]s 挡不住还没关的浏览器。请把 %[1]s 换成新的口令再启动（不用加 %[2]s），登录过的浏览器就都要重新登录。\n" +
		"%[1]s is set, so %[2]s alone cannot sign out browsers that are still open. Change %[1]s to a new value and start again without %[2]s; every browser will then have to sign in again"
	warmReturnLocked = "这个浏览器还没登录过，或者登录已经过期。关掉浏览器或程序，不会弄丢放下的愿。\n\n" +
		"· 许愿时用的是别的浏览器：用那个浏览器打开这个地址。\n" +
		"· 换了浏览器，或清过浏览数据：在运行程序的那台电脑上，用终端里最新打印的那条带口令的链接打开。\n" +
		"· 从别的网页或消息里点链接进来的：请在地址栏里重新输入一次这个地址。\n\n" +
		"This browser has not signed in yet, or its sign-in has expired. Closing the browser or the program does not lose any wish.\n\n" +
		"- Wished in another browser? Open this address there.\n" +
		"- New browser, or cleared browsing data? Use the latest link with the token, printed in the terminal on the computer running the program.\n" +
		"- Followed a link from another page or message? Type this address in the address bar once.\n"
)

// warmReturnNotice 是启动时打在终端里的话；自己设了口令的人，换口令才是让大家重新登录的办法。
func warmReturnNotice(listen, userToken string) string {
	zh, en := "在原来的启动命令后面加 "+forgetFlag, "restart with "+forgetFlag
	if strings.TrimSpace(userToken) != "" {
		zh, en = "把 "+lanTokenEnv+" 换成新的口令再启动", "restart with a new "+lanTokenEnv
	}
	return fmt.Sprintf(warmReturnHint, listen, zh, en)
}

// returnKeyDir 放回访钥匙。同一把钥匙还用来证明「占着端口的就是自己人」（already_open.go，用途前缀不同）。
func returnKeyDir(dataDir string) string { return filepath.Join(dataDir, "return") }

// warmReturn 给出 app 的外层；局域网模式返回空，守卫原样。
func warmReturn(listen, dataDir, userToken string, forget bool, now func() time.Time) ([]guardLayer, error) {
	userToken = strings.TrimSpace(userToken)
	dir := returnKeyDir(dataDir)
	if forget && userToken != "" {
		return nil, fmt.Errorf(warmForgetRefused, lanTokenEnv, forgetFlag)
	}
	if forget {
		if err := os.Remove(filepath.Join(dir, "healing.key")); err != nil && !os.IsNotExist(err) {
			return nil, err
		}
	}
	if !isLoopbackListen(listen) {
		return nil, nil
	}
	key, err := localHealingKey(dir)
	if err != nil {
		return nil, err
	}
	return []guardLayer{returnPass{key: key, userToken: userToken, now: now}.layer}, nil
}

// returnPass 签发和核对回访凭证，格式是「到期的 Unix 秒.签名」。
type returnPass struct {
	key       [32]byte
	userToken string
	now       func() time.Time
}

func (p returnPass) sign(expiry string) string {
	mac := hmac.New(sha256.New, p.key[:])
	mac.Write([]byte("warm-return/v1\x00" + p.userToken + "\x00" + expiry))
	return expiry + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

func (p returnPass) valid(pass string) bool {
	expiry, _, _ := strings.Cut(pass, ".")
	sec, err := strconv.ParseInt(expiry, 10, 64)
	left := time.Unix(sec, 0).Sub(p.now())
	return err == nil && tokenEqual(pass, p.sign(expiry)) && left > 0 && left <= returnMaxAge+clockSlack
}

// layer 套在口令守卫外面：凭证对，就替这个浏览器把当次口令补上，其余检查一条不少。
func (p returnPass) layer(next http.Handler, token string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		answerWho(w, r, p.key, token)
		name := returnCookiePrefix + strings.TrimPrefix(tokenCookieName(r), tokenCookiePrefix)
		c, err := r.Cookie(name)
		known := err == nil && p.valid(c.Value)
		if known {
			r = r.Clone(r.Context())
			r.Header.Set("X-XYZ-Token", token)
			w.Header().Set(returnHeader, "1")
		}
		if r.Method == http.MethodGet && r.URL.Path == "/" {
			if !known && !tokenEqual(r.URL.Query().Get("token"), token) && !requestHasToken(r, token) {
				http.Error(w, warmReturnLocked, http.StatusForbidden)
				return
			}
			pass := p.sign(strconv.FormatInt(p.now().Add(returnMaxAge).Unix(), 10))
			http.SetCookie(w, &http.Cookie{Name: name, Value: pass, Path: "/", MaxAge: int(returnMaxAge.Seconds()), HttpOnly: true, SameSite: http.SameSiteStrictMode})
		}
		next.ServeHTTP(w, r)
	})
}
