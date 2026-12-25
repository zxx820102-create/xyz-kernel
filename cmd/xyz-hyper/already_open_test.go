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
			// 想用新的数据目录再开：不是同一份数据，不能把别人的链接拿出来。
			if command == "app" {
				code, out, errs = secondStart(t, home, command, addr, t.TempDir())
				if code != 1 || strings.Contains(out+errs, "token=") || !strings.Contains(errs, "多半就是之前开的那个") {
					t.Errorf("换了数据目录应说清端口被占、不给链接：退出码 %d\n%s%s", code, out, errs)
				}
			}
		})
	}
}

// 端口被别的程序占着：不印打不开的链接，不动数据，也不把存着的口令交出去。
func TestSecondStartWhenAnotherProgramHasThePort(t *testing.T) {
	for _, tc := range []struct {
		name   string
		ours   bool // 上次是我们开在这个端口上（后来没了，被别人占去）
		status int  // 占着端口的程序怎么回
		want   string
	}{
		{"上次开在这里，现在换了别人", true, http.StatusOK, "被别的程序占着"},
		{"上次开在别处，这里的程序也要口令", false, http.StatusForbidden, "多半就是之前开的那个"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var handed atomic.Int32
			other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get("Authorization") != "" {
					handed.Add(1)
				}
				w.WriteHeader(tc.status)
			}))
			defer other.Close()
			addr, home := other.Listener.Addr().String(), t.TempDir()
			remembered := "127.0.0.1:1"
			if tc.ours {
				remembered = addr
			}
			dir := filepath.Join(home, ".xyz", "heal")
			if _, err := rememberRunning(dir, remembered, "a-token-from-last-time"); err != nil {
				t.Fatal(err)
			}
			code, out, errs := secondStart(t, home, "heal", addr)
			if code != 1 || strings.Contains(out+errs, "token=") || !strings.Contains(errs, tc.want) || strings.Contains(errs, "bind:") {
				t.Errorf("应说人话并退出码 1，得 %d\n%s%s", code, out, errs)
			}
			if handed.Load() != 0 {
				t.Error("把口令交给了占着端口的程序")
			}
			if raw, _ := os.ReadFile(filepath.Join(dir, tokenFileName)); string(raw) != "a-token-from-last-time\n" {
				t.Errorf("没开成就不该换掉口令文件：%q", raw)
			}
			if _, err := os.Stat(filepath.Join(dir, "store")); err == nil {
				t.Error("没开成就不该去开数据")
			}
		})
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
