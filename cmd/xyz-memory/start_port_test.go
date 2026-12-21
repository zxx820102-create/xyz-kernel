package main

import (
	"bytes"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// PIT-S1221-10：start 没有端口参数，默认端口被占时悄悄换随机端口。（候选措辞）
func TestParseStartPort(t *testing.T) {
	o, err := parse([]string{"start", "--port", "8800", "--no-open"})
	if err != nil || o.listen != "127.0.0.1:8800" || !o.noOpen {
		t.Fatalf("start --port: %+v %v", o, err)
	}
	o, err = parse([]string{"studio", "--key", "k", "--dir", "d", "--port", "8801"})
	if err != nil || o.listen != "127.0.0.1:8801" {
		t.Fatalf("studio --port: %+v %v", o, err)
	}
	for _, bad := range [][]string{
		{"start", "--port", "0"}, {"start", "--port", "65536"}, {"start", "--port", "abc"}, {"start", "--port", "-1"},
		{"start", "--port", "80 "}, {"start", "--port"},
		{"start", "--port", "8800", "--listen", "127.0.0.1:8801"}, // 两个都写：说不清要哪个
	} {
		if _, err := parse(bad); err == nil {
			t.Errorf("%q must be refused", bad)
		}
	}
	if got, err := runOut(t, "start", "--help"); err != nil || !strings.Contains(got, "start [--no-open] [--port N]") {
		t.Fatalf("help must show --port: %q %v", got, err)
	}
	if _, err := runOut(t, "start", "--port", "99999"); err == nil || !strings.Contains(err.Error(), "1 到 65535") {
		t.Fatalf("a bad port must say what a port is: %v", err)
	}
}

func TestDefaultPortBusySaysWhichPort(t *testing.T) {
	hold, err := net.Listen("tcp", "127.0.0.1:8798")
	if err != nil {
		t.Skip("8798 is in use on this machine")
	}
	defer hold.Close()
	var out bytes.Buffer
	_, ln, err := listenStudio(t.TempDir(), [32]byte{}, "", &out, false)
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	port := strconv.Itoa(ln.Addr().(*net.TCPAddr).Port)
	for _, want := range []string{"8798", "被占用", port, "--port", "is already in use"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("must say %q:\n%s", want, out.String())
		}
	}
}

func TestExplicitPortBusyRefuses(t *testing.T) {
	setTestHome(t)
	hold, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer hold.Close()
	port := strconv.Itoa(hold.Addr().(*net.TCPAddr).Port)
	var out bytes.Buffer
	err = run([]string{"start", "--no-open", "--port", port}, strings.NewReader(""), &out, false, false)
	if err == nil || !strings.Contains(err.Error(), "端口 "+port+" 被占用") || !strings.Contains(err.Error(), "没有换别的端口") || !strings.Contains(err.Error(), "--port") {
		t.Fatalf("a port the person chose must be refused, not swapped: %v", err)
	}
	if strings.Contains(out.String(), "token=") {
		t.Fatalf("nothing may be served: %s", out.String())
	}
}

type lockedBuf struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (l *lockedBuf) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}
func (l *lockedBuf) String() string { l.mu.Lock(); defer l.mu.Unlock(); return l.b.String() }

// 选定的端口真的用上，而且写进会话文件：之后再跑一次 start 会回到同一个实例。
func TestExplicitPortServesAndIsRemembered(t *testing.T) {
	home := setTestHome(t)
	probe, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := strconv.Itoa(probe.Addr().(*net.TCPAddr).Port)
	probe.Close()
	out := &lockedBuf{}
	go func() {
		_ = run([]string{"start", "--no-open", "--port", port}, strings.NewReader(""), out, false, false)
	}()
	var resp *http.Response
	for i := 0; i < 60; i++ {
		if resp, err = http.Get("http://127.0.0.1:" + port + "/"); err == nil {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if err != nil {
		t.Fatalf("nothing is listening on the chosen port: %v\n%s", err, out.String())
	}
	resp.Body.Close()
	base, err := defaultMemoryDir()
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(base, "vault", studioSessionFile))
	if err != nil || !strings.Contains(string(raw), "127.0.0.1:"+port) {
		t.Fatalf("session file must remember the chosen port: %q %v (home %s)", raw, err, home)
	}
}

// 同一个端口再跑一次 start：回到正在跑的那个实例，而不是被「端口被占用」拦下。
func TestExplicitPortRerunReusesRunningStudio(t *testing.T) {
	setTestHome(t)
	probe, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := strconv.Itoa(probe.Addr().(*net.TCPAddr).Port)
	probe.Close()
	out := &lockedBuf{}
	go func() {
		_ = run([]string{"start", "--no-open", "--port", port}, strings.NewReader(""), out, false, false)
	}()
	up := false
	for i := 0; i < 60 && !up; i++ {
		if resp, err := http.Get("http://127.0.0.1:" + port + "/"); err == nil {
			resp.Body.Close()
			up = true
		} else {
			time.Sleep(50 * time.Millisecond)
		}
	}
	if !up {
		t.Fatalf("first start never came up:\n%s", out.String())
	}
	var again bytes.Buffer
	if err := run([]string{"start", "--no-open", "--port", port}, strings.NewReader(""), &again, false, false); err != nil || !strings.Contains(again.String(), "已在运行") {
		t.Fatalf("a second start on the same port must return to the running one: %v\n%s", err, again.String())
	}
}
