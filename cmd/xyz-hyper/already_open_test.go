package main

import (
	"bytes"
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// 没关又开一次，走的是真程序：命令、参数、退出码、终端里的字都按真的来。
func TestServiceHelper(t *testing.T) {
	args := os.Getenv("XYZ_TEST_SERVICE")
	if args == "" {
		return
	}
	a := append([]string{"xyz-hyper"}, strings.Split(args, "\n")...)
	buildCommandTable()[a[1]](a)
}

func serviceCommand(ctx context.Context, home string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestServiceHelper$")
	cmd.Env = append(os.Environ(), "XYZ_TEST_SERVICE="+strings.Join(args, "\n"), lanTokenEnv+"=", "HOME="+home, "USERPROFILE="+home, "XYZ_CARE_DATA_DIR="+filepath.Join(home, "care"))
	return cmd
}

// secondStart 再开一次，等它自己退出；没退出就是没认出端口被占。
func secondStart(t *testing.T, home string, args ...string) (int, string, string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := serviceCommand(ctx, home, args...)
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	err := cmd.Run()
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		t.Fatal(err)
	}
	return cmd.ProcessState.ExitCode(), out.String(), errb.String()
}

func freeAddr(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	return ln.Addr().String()
}

func TestSecondStartGivesTheWorkingLink(t *testing.T) {
	for _, command := range []string{"app", "heal"} {
		t.Run(command, func(t *testing.T) {
			home, addr := t.TempDir(), freeAddr(t)
			link, _ := startService(t, home, command, addr)
			code, out, errs := secondStart(t, home, command, addr)
			if code != 0 || !strings.Contains(out, "已经开着了") || !strings.Contains(out, link) || errs != "" {
				t.Fatalf("应说已经开着了并给出原来那条能用的链接：退出码 %d\n%s%s", code, out, errs)
			}
			if got, _ := visit(t, link, nil); got != http.StatusSeeOther {
				t.Errorf("给出的链接应打得开，得 %d", got)
			}
			// 开着的时候想忘记浏览器：没做成就要说没做成，不能报成功。
			_, cookies := visit(t, link, nil)
			code, out, errs = secondStart(t, home, command, addr, forgetFlag)
			if code != 1 || strings.Contains(out+errs, "token=") || !strings.Contains(errs, "没有执行 "+forgetFlag) {
				t.Errorf("应说清 %s 没有执行：退出码 %d\n%s%s", forgetFlag, code, out, errs)
			}
			if got, _ := visit(t, "http://"+addr+"/", closeBrowser(cookies)); got != http.StatusOK {
				t.Errorf("没执行就不该动钥匙，登录过的浏览器应照旧能进，得 %d", got)
			}
			// 换了数据目录：不是同一份数据，认不出来，不能把别人的链接拿出来。
			if command == "app" {
				code, out, errs = secondStart(t, home, command, addr, t.TempDir())
				if code != 1 || strings.Contains(out+errs, "token=") || !strings.Contains(errs, "被别的程序占着") {
					t.Errorf("换了数据目录应说清端口被占、不给链接：退出码 %d\n%s%s", code, out, errs)
				}
			}
		})
	}
}

// 自己设了口令的：认得出已经开着，但存着的旧口令不是它此刻用的，不能拿来当链接印。
func TestSecondStartDoesNotPrintAStaleToken(t *testing.T) {
	home, addr := t.TempDir(), freeAddr(t)
	_, stop := startService(t, home, "heal", addr) // 留下一份自动口令
	stop()
	running := serviceCommand(context.Background(), home, "heal", addr)
	running.Env = append(running.Env, lanTokenEnv+"=user-chosen-token-1")
	if err := running.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = running.Process.Kill(); _ = running.Wait() }()
	for i := 0; i < 100; i++ {
		if c, err := net.Dial("tcp", addr); err == nil {
			_ = c.Close()
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	code, out, errs := secondStart(t, home, "heal", addr)
	if code != 0 || !strings.Contains(out, "已经开着了") || strings.Contains(out+errs, "token=") {
		t.Errorf("应只说已经开着了、去原来的窗口找链接：退出码 %d\n%s%s", code, out, errs)
	}
}

// 端口被别的程序占着，哪怕它装得很像：不给链接、不交口令、不动数据，也不劝人去打开那个地址。
func TestSecondStartIsNotFooledByAnImpostor(t *testing.T) {
	home := t.TempDir()
	dir := filepath.Join(home, ".xyz", "heal")
	// 真的 heal 开在别处，用的是同一个数据目录；冒充者可以把话转给它。
	realAddr := freeAddr(t)
	startService(t, home, "heal", realAddr)
	saved, err := os.ReadFile(filepath.Join(dir, tokenFileName))
	if err != nil {
		t.Fatal(err)
	}
	relay := func(w http.ResponseWriter, r *http.Request) {
		req, _ := http.NewRequest(r.Method, "http://"+realAddr+r.URL.Path, nil)
		req.Header = r.Header.Clone()
		req.Host = r.Host
		res, err := http.DefaultTransport.RoundTrip(req)
		if err != nil {
			t.Error(err)
			return
		}
		defer res.Body.Close()
		if res.Header.Get(proofHeader) == "" {
			t.Error("真程序没应答，这条中继测试就白测了")
		}
		for k, v := range res.Header {
			w.Header()[k] = v
		}
		w.WriteHeader(res.StatusCode)
	}
	for name, answer := range map[string]http.HandlerFunc{
		"普通网页服务": func(w http.ResponseWriter, r *http.Request) {},
		"学我们的样子，不带口令 403、带就 200": func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("Authorization") == "" {
				w.WriteHeader(http.StatusForbidden)
			}
		},
		"乱写一个签名": func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set(proofHeader, strings.Repeat("0", 64)+" "+strings.Repeat("0", 64))
			w.WriteHeader(http.StatusForbidden)
		},
		"把随机数转给开在别处的真程序": relay,
	} {
		t.Run(name, func(t *testing.T) {
			var handed atomic.Int32
			fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				for _, v := range r.Header {
					if strings.Contains(strings.Join(v, " "), strings.TrimSpace(string(saved))) {
						handed.Add(1)
					}
				}
				answer(w, r)
			}))
			defer fake.Close()
			code, out, errs := secondStart(t, home, "heal", fake.Listener.Addr().String())
			if code != 1 || strings.Contains(out+errs, "token=") || !strings.Contains(errs, "被别的程序占着") || !strings.Contains(errs, "先别在浏览器里打开") {
				t.Errorf("应当作别的程序：退出码 %d\n%s%s", code, out, errs)
			}
			if handed.Load() != 0 {
				t.Error("把口令交给了占着端口的程序")
			}
			if raw, _ := os.ReadFile(filepath.Join(dir, tokenFileName)); string(raw) != string(saved) {
				t.Error("没开成就不该换掉口令文件")
			}
		})
	}
}

// 真程序关掉以后，冒充者占住同一个端口：学它回 403／200，或者照着念它生前签过的字，都不认。
func TestSecondStartIsNotFooledOnTheSamePort(t *testing.T) {
	home, addr := t.TempDir(), freeAddr(t)
	_, stop := startService(t, home, "heal", addr)
	req, err := http.NewRequest(http.MethodGet, "http://"+addr+"/healthz", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set(whoHeader, strings.Repeat("a", nonceLen))
	res, err := (&http.Transport{DisableKeepAlives: true}).RoundTrip(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	recorded := res.Header.Get(proofHeader)
	if recorded == "" || res.StatusCode != http.StatusForbidden {
		t.Errorf("没口令的照旧 403，签名放在响应头里：%d %q", res.StatusCode, recorded)
	}
	// 把域名指到本机的网页也能连上来；对它不签名，不然固定的一个数能换来固定的答案。
	req.Host = "evil.example:" + addr[strings.LastIndexByte(addr, ':')+1:]
	if res, err = (&http.Transport{DisableKeepAlives: true}).RoundTrip(req); err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	if got := res.Header.Get(proofHeader); got != "" {
		t.Errorf("用别的域名来问也签了：%q", got)
	}
	stop()
	for name, proof := range map[string]string{"学它回 403 和 200": "", "照着念旧签名": recorded} {
		t.Run(name, func(t *testing.T) {
			ln, err := net.Listen("tcp", addr)
			if err != nil {
				t.Fatal(err)
			}
			var handed atomic.Int32
			fake := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set(proofHeader, proof)
				if r.Header.Get("Authorization") == "" {
					w.WriteHeader(http.StatusForbidden)
					return
				}
				handed.Add(1)
			})}
			go func() { _ = fake.Serve(ln) }()
			defer fake.Close()
			code, out, errs := secondStart(t, home, "heal", addr)
			if code != 1 || strings.Contains(out+errs, "token=") || strings.Contains(out, "已经开着了") {
				t.Errorf("不该认：退出码 %d\n%s%s", code, out, errs)
			}
			if handed.Load() != 0 {
				t.Error("把口令递给了冒充者")
			}
			if !strings.Contains(errs, "启动，让旧的登录作废") || !strings.Contains(errs, "so old sign-ins stop working") {
				t.Errorf("刚打开过这个地址的人要知道怎么作废旧登录：%s", errs)
			}
		})
	}
}

// 第一次就几乎同时开两个：先占到端口的那个还在开数据，另一个要等它开口，不能抢先说成「别的程序」。
func TestSecondStartWaitsForTheFirstToFinishOpening(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	listen, dir := ln.Addr().String(), filepath.Join(t.TempDir(), "data")
	go func() {
		time.Sleep(300 * time.Millisecond) // 开数据的工夫；钥匙和口令都还没有
		layers, err := warmReturn(listen, dir, "", false, time.Now)
		if err != nil {
			t.Error(err)
			return
		}
		if _, err := writeTokenFile(dir, "token-of-the-first-one"); err != nil {
			t.Error(err)
			return
		}
		srv, lim := newProductionServer(ln, listen, http.NotFoundHandler(), "token-of-the-first-one")
		srv.Handler = layers[0](srv.Handler, "token-of-the-first-one")
		_ = srv.Serve(lim)
	}()
	reachable, ours, link := whoIsThere(listen, dir)
	if !reachable || !ours || link != "http://"+listen+"/?token=token-of-the-first-one" {
		t.Errorf("应等到它开口并认出来：reachable=%v ours=%v link=%q", reachable, ours, link)
	}
}

// heal 也认得登录过的浏览器：重启后直接打开原地址能进，陌生浏览器不能，--forget-browsers 作废。
func TestHealReturnAfterRestart(t *testing.T) {
	home, addr := t.TempDir(), freeAddr(t)
	link, stop := startService(t, home, "heal", addr)
	_, cookies := visit(t, link, nil)
	back := closeBrowser(cookies)
	stop()
	_, stop = startService(t, home, "heal", addr)
	if code, _ := visit(t, "http://"+addr+"/", back); code != http.StatusOK {
		t.Errorf("登录过的浏览器重启后应直接能进，得 %d", code)
	}
	if code, _ := visit(t, "http://"+addr+"/api/wishes", nil); code != http.StatusForbidden {
		t.Errorf("没登录过的应 403，得 %d", code)
	}
	stop()
	_, stop = startService(t, home, "heal", addr, forgetFlag)
	defer stop()
	if code, _ := visit(t, "http://"+addr+"/", back); code != http.StatusForbidden {
		t.Errorf("%s 之后旧浏览器应重新登录，得 %d", forgetFlag, code)
	}
}
