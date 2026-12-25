package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// 回来的路：许愿的人第二天用同一个浏览器打开同一个地址，还能看到自己的愿。
//
// 口令照旧每次启动换新，旧链接照旧作废。多出来的只有一张「回访凭证」：用当次链接登录成功的浏览器，
// 会收到一个 HttpOnly + SameSite=Strict 的长期 cookie，下次凭它进门，不用再翻终端。
//   - 只在回环监听时发、时认。--lan 模式不接这一层，行为与从前一样。
//   - 凭证由数据目录里只有本人可读的随机钥匙算出（建、读、权限检查都沿用 localHealingKey）。
//   - 自己设了 XYZ_APP_TOKEN 的，口令也算进去：换口令，旧凭证一起作废。
//   - --forget-browsers 换新钥匙，所有登录过的浏览器都要重新用链接登录。
const (
	forgetFlag         = "--forget-browsers"
	returnCookiePrefix = "xyz_return_"
	returnMaxAge       = 180 * 24 * time.Hour
	returnHeader       = "X-Warm-Return" // 告诉页面「这个浏览器下次能直接回来」，好把话说准
)

// 候选措辞，待主人定。
const (
	warmReturnHint = "第一次请用下面的链接登录；之后 180 天内，同一个浏览器直接打开 http://%[1]s/ 就能回来（程序要开着）。\n" +
		"想让登录过的浏览器都重新登录：停下程序，在原来的启动命令后面加 " + forgetFlag + "。\n" +
		"Sign in with the link below the first time; for the next 180 days the same browser can just open http://%[1]s/ (while this program runs). To make every browser sign in again, stop and restart with " + forgetFlag + ".\n"
	warmReturnLocked = "这个浏览器还没登录过，或者登录已经过期。关掉浏览器或程序，不会弄丢放下的愿。\n\n" +
		"· 许愿时用的是别的浏览器：用那个浏览器打开这个地址。\n" +
		"· 换了浏览器，或清过浏览数据：在运行程序的那台电脑上，用终端里最新打印的那条带口令的链接打开。\n\n" +
		"This browser has not signed in yet, or its sign-in has expired. Closing the browser or the program does not lose any wish.\n\n" +
		"- Wished in another browser? Open this address there.\n" +
		"- New browser, or cleared browsing data? Use the latest link with the token, printed in the terminal on the computer running the program.\n"
)

// warmReturn 给出 app 的外层；局域网模式返回空，守卫原样。
func warmReturn(listen, dataDir, userToken string, forget bool) ([]guardLayer, error) {
	dir := filepath.Join(dataDir, "return")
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
	mac := hmac.New(sha256.New, key[:])
	mac.Write([]byte("warm-return/v1\x00" + strings.TrimSpace(userToken)))
	return []guardLayer{returnLayer(base64.RawURLEncoding.EncodeToString(mac.Sum(nil)))}, nil
}

// returnLayer 套在口令守卫外面：凭证对，就替这个浏览器把当次口令补上，其余检查一条不少。
func returnLayer(pass string) guardLayer {
	return func(next http.Handler, token string) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			name := returnCookiePrefix + strings.TrimPrefix(tokenCookieName(r), tokenCookiePrefix)
			c, err := r.Cookie(name)
			known := err == nil && tokenEqual(c.Value, pass)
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
				http.SetCookie(w, &http.Cookie{Name: name, Value: pass, Path: "/", MaxAge: int(returnMaxAge.Seconds()), HttpOnly: true, SameSite: http.SameSiteStrictMode})
			}
			next.ServeHTTP(w, r)
		})
	}
}
