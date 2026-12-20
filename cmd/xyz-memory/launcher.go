package main

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
)

// Double-click launcher for macOS (S0). All visible lines are candidate copy (候选措辞).
const (
	launcherEnv        = "XYZ_MEMORY_LAUNCHER"
	launcherFileName   = "星际疗愈（内测）.command"
	launcherNeedBeta   = "桌面图标还在内测，要加 --beta 才装：xyz-memory install-launcher --beta\nThe desktop launcher is a beta. Add --beta to install it: xyz-memory install-launcher --beta"
	launcherReady      = "正在用浏览器打开（内测）。这个窗口别关，关了页面就停了。\nOpening in your browser (beta). Keep this window open; closing it stops the page."
	launcherReused     = "已经开着了，正在浏览器里再打开一次。这个窗口可以关掉。\nAlready running; opening it in your browser again. You can close this window."
	launcherOpenFailed = "浏览器没能自己打开。请关掉这个窗口，再双击一次桌面上的图标。\nThe browser did not open. Close this window and double-click the desktop icon again."
)

var errLauncherBeta = errors.New(launcherNeedBeta)

// launchMode: started from the desktop icon, so open the browser and keep the token off the screen.
func launchMode() bool { return os.Getenv(launcherEnv) == "1" }

func launcherScript(exe string) string {
	return "#!/bin/sh\n" + launcherEnv + "=1 exec " + shellQuote(exe) + " start\n"
}

// installLauncher never overwrites: a file of the same name on the desktop is left alone.
func installLauncher(desktop, exe string, out io.Writer) error {
	p := filepath.Join(desktop, launcherFileName)
	f, err := os.OpenFile(p, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o755)
	if errors.Is(err, fs.ErrExist) {
		_, err = fmt.Fprintf(out, "桌面上已经有同名文件，没有改动：%s\nA file with this name is already on the desktop; left unchanged: %s\n", p, p)
		return err
	}
	if err != nil {
		return err
	}
	_, werr := f.WriteString(launcherScript(exe))
	if cerr := f.Close(); werr == nil {
		werr = cerr
	}
	if werr != nil {
		return werr
	}
	_, err = fmt.Fprintf(out, "已放到桌面：%s\n双击它就能打开（内测，先只给自己用）。\nPlaced on the desktop: %s\nDouble-click it to open (beta; for your own use first).\n", p, p)
	return err
}

func runInstallLauncher(out io.Writer) error {
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	exe, err := os.Executable()
	if err == nil {
		exe, err = filepath.EvalSymlinks(exe)
	}
	if err != nil {
		return err
	}
	return installLauncher(filepath.Join(home, "Desktop"), exe, out)
}
