package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"

	core "github.com/zxx820102-create/xyz-kernel/kernel"
)

func healDataDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil || !filepath.IsAbs(home) {
		return "", fmt.Errorf("需要当前用户的主目录")
	}
	return filepath.Join(home, ".xyz", "heal"), nil
}

func runHealingPortal(listenAddr string, lan, forget bool) {
	dir, err := healDataDir()
	if err != nil {
		fmt.Fprintf(os.Stderr, "heal: %v\n", err)
		os.Exit(1)
	}
	ln := claimListen("heal", listenAddr, lan, forget, dir)
	userToken := os.Getenv(lanTokenEnv)
	outer, err := warmReturn(listenAddr, dir, userToken, forget, time.Now)
	if err != nil {
		fmt.Fprintf(os.Stderr, "heal 启动失败：%v\n", err)
		os.Exit(1)
	}
	srv, err := NewHealingPortalServer(dir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "heal 启动失败：%v\n", err)
		os.Exit(1)
	}
	// 门户靠 Ctrl-C / 终止信号收摊：先 Checkpoint 再关库（serveGuarded 只会 os.Exit，不跑 defer）。
	sigc := make(chan os.Signal, 1)
	signal.Notify(sigc, os.Interrupt, syscall.SIGTERM)
	go func() {
		<-sigc
		if err := srv.Shutdown(); err != nil {
			fmt.Fprintf(os.Stderr, "heal 收摊出错：%v\n", err)
			os.Exit(1)
		}
		os.Exit(0)
	}()
	fmt.Printf("许愿静室 / Wish room: http://%s\n", listenAddr)
	if len(outer) > 0 {
		fmt.Print(warmReturnNotice(listenAddr, userToken))
	}
	serveGuarded("heal", ln, listenAddr, lan, dir, srv.Handler(), outer...)
}

// cmdHeal is the `heal` entry: `heal [addr] [--lan]` starts the portal; `heal --read-private <id>` and
// `heal --list-private` are the offline check step from docs/HEALING-WEAVE.md (reads this machine's store, plaintext only to the terminal).
func cmdHeal(a []string) {
	if code, handled := healOffline(a, os.Stdout, os.Stderr, stdoutIsTerminal()); handled {
		os.Exit(code)
	}
	a, lan := takeLanFlag(a)
	a, forget := takeFlag(a, forgetFlag)
	runHealingPortal(argOr(a, 2, defaultHealAddr), lan, forget)
}

// healOffline runs an offline sub-action if `a` asks for one. handled=false means "not an offline call".
func healOffline(a []string, stdout, stderr io.Writer, tty bool) (code int, handled bool) {
	for i, arg := range a {
		if arg != "--read-private" && arg != listPrivateFlag {
			continue
		}
		if arg != listPrivateFlag && i+1 >= len(a) {
			fmt.Fprintf(stderr, "heal --read-private 需要一个愿的 id；想看全部，用 heal %s\n", listPrivateFlag)
			return 2, true
		}
		dir, err := healDataDir()
		if err != nil {
			fmt.Fprintf(stderr, "heal: %v\n", err)
			return 1, true
		}
		if arg == listPrivateFlag {
			return listPrivateWishes(dir, stdout, stderr, tty), true
		}
		return readPrivateWish(dir, a[i+1], stdout, stderr, tty), true
	}
	return 0, false
}

var healWishIDRe = regexp.MustCompile(`^[0-9a-f]{20}$`)

func stdoutIsTerminal() bool {
	st, err := os.Stdout.Stat()
	return err == nil && st.Mode()&os.ModeCharDevice != 0
}

// openPrivateSea opens the local store for a terminal-only read; nil means refused, with the exit code.
func openPrivateSea(dir string, stderr io.Writer, tty bool) (*core.DistributedWishSea, int) {
	if !tty {
		fmt.Fprintln(stderr, "heal: 拒绝：私愿明文只给终端看，标准输出不是终端（别重定向或接管道）。"+terminalOnlyNote)
		return nil, 2
	}
	keyPath := filepath.Join(dir, "healing.key")
	if _, err := os.Lstat(keyPath); err != nil {
		fmt.Fprintf(stderr, "heal: 本机没有 %s，没有可核对的私愿库\n", keyPath)
		return nil, 1
	}
	if st, err := os.Stat(filepath.Join(dir, "store")); err != nil || !st.IsDir() {
		fmt.Fprintf(stderr, "heal: 本机没有私愿库 %s\n", filepath.Join(dir, "store"))
		return nil, 1
	}
	key, err := readHealingKey(keyPath)
	if err != nil {
		fmt.Fprintf(stderr, "heal: %v\n", err)
		return nil, 1
	}
	sea, err := core.OpenDistributedWishSea(dir, &key)
	if err != nil {
		fmt.Fprintf(stderr, "heal: 打开私愿库失败：%v\n", err)
		return nil, 1
	}
	return sea, 0
}

// readPrivateWish opens the local store read-only in spirit (it never creates a key or a directory),
// decrypts one private wish and prints it. Plaintext goes only to memory and to a terminal: if stdout is
// not a terminal (a pipe or a file) it refuses before opening anything.
func readPrivateWish(dir, id string, stdout, stderr io.Writer, tty bool) int {
	id = strings.TrimPrefix(strings.TrimSpace(id), "priv_wish/")
	if !healWishIDRe.MatchString(id) {
		fmt.Fprintln(stderr, "heal: 愿的 id 应是 20 位小写十六进制（也可写成 priv_wish/<id>）")
		return 2
	}
	sea, code := openPrivateSea(dir, stderr, tty)
	if sea == nil {
		return code
	}
	defer sea.Close()
	plain, err := sea.ReadPrivateWish(id)
	if err != nil {
		fmt.Fprintf(stderr, "heal: 读不出这条私愿：%v\n", err)
		return 1
	}
	var cw core.CommonsWish
	if json.Unmarshal(plain, &cw) != nil {
		fmt.Fprintf(stderr, "heal: 私愿内容格式不对\n")
		return 1
	}
	fmt.Fprintf(stdout, "愿 %s（私愿，只在本机）\n标签：%s\n愿主：%s\n内容：%s\n", cw.ID, healPlain(cw.Tag), healPlain(cw.WisherID), healPlain(cw.Description))
	return 0
}

// healPlain strips terminal control characters so a stored text cannot drive the terminal.
func healPlain(s string) string {
	return strings.Map(func(r rune) rune {
		if r == '\n' || r == '\t' || (r >= 0x20 && r != 0x7f && !(r >= 0x80 && r <= 0x9f)) {
			return r
		}
		return -1
	}, s)
}
