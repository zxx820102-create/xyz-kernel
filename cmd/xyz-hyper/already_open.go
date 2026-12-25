package main

import (
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	core "github.com/zxx820102-create/xyz-kernel/kernel"
)

// 没关又开一次：先占住端口，再开数据、换口令、印链接。占不到就不印打不开的链接，
// 也不去动正在运行的那个程序的口令文件和数据。
//
// 是不是「我们自己已经开着」这样认：启动时把监听地址记在口令文件旁边（addressFileName）。
// 只有地址对得上，才拿存着的口令去问一声；对方不带口令回 403、带口令回 200，才说是自己人。
// 地址对不上就不问，免得把口令交给占着端口的陌生程序。
const addressFileName = "app-address"

// 候选措辞，待主人定。
const (
	alreadyOpenText = "已经开着了，不用再开一次。浏览器请打开：%[1]s\n" +
		"想关掉重开：到原来那个终端窗口按 Ctrl+C，再运行这条命令。\n" +
		"It is already running. Open this in your browser: %[1]s\n" +
		"To restart it, press Ctrl+C in the original terminal window, then run this command again.\n"
	maybeOpenText = "没有再开一个：%[1]s 上已经有一个要口令的程序在运行，多半就是之前开的那个。\n" +
		"请用原来那个终端窗口里的链接。想关掉重开：到原来那个窗口按 Ctrl+C。想另开一个：在命令后面写别的端口，例如 xyz-hyper %[2]s %[3]s\n" +
		"Not started: something that asks for a token is already running at %[1]s, most likely the one you opened earlier. Use the link in its terminal window, or press Ctrl+C there first.\n"
	portTakenText = "没有打开：%[1]s 被别的程序占着。请在命令后面写别的端口，例如 xyz-hyper %[2]s %[3]s\n" +
		"Not started: another program is using %[1]s. Try another port, for example: xyz-hyper %[2]s %[3]s\n"
)

// claimListen 检查绑定规则并占住端口；做不到就说清楚并退出。
func claimListen(name, listen string, lan bool, tokenDir string) net.Listener {
	if _, err := resolveBindAuth(listen, lan, os.Getenv); err != nil {
		fmt.Fprintf(os.Stderr, "%s: %v\n", name, err)
		os.Exit(2)
	}
	ln, err := net.Listen("tcp", listen)
	if err == nil {
		return ln
	}
	if link := runningLink(listen, tokenDir); link != "" {
		fmt.Printf(alreadyOpenText, link)
		os.Exit(0)
	}
	fmt.Fprint(os.Stderr, whyNotOpen(strings.TrimPrefix(name, "warm "), listen, err))
	os.Exit(1)
	return nil
}

func whyNotOpen(command, listen string, cause error) string {
	host, port, _ := net.SplitHostPort(listen)
	n, _ := strconv.Atoi(port)
	other := net.JoinHostPort(host, strconv.Itoa(n+10))
	switch code := probeStatus(listen, ""); {
	case code == http.StatusForbidden:
		return fmt.Sprintf(maybeOpenText, listen, command, other)
	case code >= 0:
		return fmt.Sprintf(portTakenText, listen, command, other)
	}
	return fmt.Sprintf("没有打开 / Not started: %v\n", cause)
}

// runningLink 在确认占着端口的就是同一个数据目录的自己人时，给出它此刻能用的链接。
func runningLink(listen, tokenDir string) string {
	addr, err := os.ReadFile(filepath.Join(tokenDir, addressFileName))
	if tokenDir == "" || err != nil || strings.TrimSpace(string(addr)) != listen {
		return ""
	}
	raw, err := os.ReadFile(filepath.Join(tokenDir, tokenFileName))
	token := strings.TrimSpace(string(raw))
	if err != nil || token == "" || probeStatus(listen, "") != http.StatusForbidden || probeStatus(listen, token) != http.StatusOK {
		return ""
	}
	return "http://" + listen + "/?token=" + token
}

// probeStatus 问一声占着端口的是谁：连不上回 -1，连得上但不是网页服务回 0，否则回状态码。
func probeStatus(listen, token string) int {
	c, err := net.DialTimeout("tcp", listen, 2*time.Second)
	if err != nil {
		return -1
	}
	_ = c.Close()
	req, err := http.NewRequest(http.MethodGet, "http://"+listen+"/healthz", nil)
	if err != nil {
		return 0
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	client := http.Client{Timeout: 2 * time.Second, Transport: &http.Transport{DisableKeepAlives: true},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Do(req)
	if err != nil {
		return 0
	}
	_ = res.Body.Close()
	return res.StatusCode
}

// rememberRunning 存下当次口令和监听地址，供本人取用，也供没关又开一次时认出自己。
func rememberRunning(dir, listen, token string) (string, error) {
	p, err := writeTokenFile(dir, token)
	if err != nil {
		return "", err
	}
	return p, core.AtomicWriteFile(filepath.Join(dir, addressFileName), []byte(listen+"\n"), 0o600)
}
