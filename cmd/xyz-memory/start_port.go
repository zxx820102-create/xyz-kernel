package main

import (
	"errors"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"syscall"
)

// defaultStudioAddr is where start listens when nobody chose a port.
const defaultStudioAddr = "127.0.0.1:8798"

// errBadPort is candidate wording (候选措辞).
var errBadPort = errors.New("--port 要写 1 到 65535 之间的数字，例如：start --port 8800\n--port needs a number from 1 to 65535, for example: start --port 8800")

// portListen turns the value of --port into a loopback address.
func portListen(v string) (string, error) {
	n, err := strconv.Atoi(v)
	if err != nil || n < 1 || n > 65535 || strconv.Itoa(n) != v {
		return "", errBadPort
	}
	return net.JoinHostPort("127.0.0.1", v), nil
}

// portBusyError (候选措辞): a port the person chose is never swapped for another one behind
// their back; say it is taken and what to do (HOW-WE-DECIDE 第 1、2 条).
func portBusyError(listen string, err error) error {
	_, port, _ := net.SplitHostPort(listen)
	c := cmdRef()
	if errors.Is(err, syscall.EADDRINUSE) {
		return fmt.Errorf("端口 %s 被占用了（也许上一个 start 还开着？），所以没有启动，也没有换别的端口。换个数字再试：%s start --port 另一个数字；不写 --port 就由程序自己挑。\n"+
			"Port %s is already in use (maybe an earlier start is still running), so nothing was started and no other port was tried. Pick another number: %s start --port OTHER_NUMBER, or leave --port out.", port, c, port, c)
	}
	return fmt.Errorf("不能在端口 %s 上启动：%v。换个数字再试：%s start --port 另一个数字\nCannot start on port %s: %v. Pick another number: %s start --port OTHER_NUMBER", port, err, c, port, err, c)
}

// notePortBusy (候选措辞) says which port the default one was swapped for.
func notePortBusy(out io.Writer, addr string) {
	if launchMode() {
		return
	}
	port := addr[strings.LastIndex(addr, ":")+1:]
	was := defaultStudioAddr[strings.LastIndex(defaultStudioAddr, ":")+1:]
	fmt.Fprintf(out, "默认端口 %s 被占用了，这次改用 %s。想自己定端口：%s start --port 数字\n"+
		"Default port %s is already in use, so this run uses %s. To pick a port yourself: %s start --port NUMBER\n", was, port, cmdRef(), was, port, cmdRef())
}
