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
	launcherEnv      = "XYZ_MEMORY_LAUNCHER"
	launcherBaseName = studioNameZH + "（内测）"
	launcherFileName = launcherBaseName + ".command"
	launcherNeedBeta = "桌面图标还在内测，要加 --beta 才装：xyz-memory install-launcher --beta\nThe desktop launcher is a beta. Add --beta to install it: xyz-memory install-launcher --beta"
	launcherReady    = "正在用浏览器打开（内测）。这个窗口别关，关了页面就停了。\nOpening in your browser (beta). Keep this window open; closing it stops the page."
	launcherReused   = "已经开着了，正在浏览器里再打开一次。这个窗口可以关掉。\nAlready running; opening it in your browser again. You can close this window."
)

var errLauncherBeta = errors.New(launcherNeedBeta)

// aiOpenedEnv is set when an AI opened the room for the person: there is no
// window to read, so what cannot be shown there must be told to the AI, and "the
// icon you used" does not exist.
const aiOpenedEnv = "XYZ_MEMORY_OPENED_BY_AI"

func openedByAI() bool { return os.Getenv(aiOpenedEnv) == "1" }

// launchMode: started from the desktop icon, so open the browser and keep the token off the screen.
func launchMode() bool { return os.Getenv(launcherEnv) == "1" }

func launcherScript(exe string) string {
	return "#!/bin/sh\n" + launcherEnv + "=1 exec " + shellQuote(exe) + " start\n"
}

// installLauncher never overwrites: a file of the same name on the desktop is left alone.
func installLauncher(desktop, exe string, out io.Writer) error {
	p := filepath.Join(desktop, launcherFileName)
	err := createDesktopFile(p, launcherScript(exe))
	if errors.Is(err, fs.ErrExist) {
		_, err = fmt.Fprintf(out, "桌面上已经有同名文件，没有改动：%s\nA file with this name is already on the desktop; left unchanged: %s\n", p, p)
		return err
	}
	if err != nil {
		return err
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

// launcherOpenFailed (候选措辞) gives a way out that does not depend on the
// browser starting by itself. The link stays off this screen on purpose.
func launcherOpenFailed() string {
	c := cmdRef()
	return "浏览器没能自己打开。先关掉这个窗口，再试一次；还是不行，就打开终端，运行下面这一行，把它打印的链接贴进浏览器：\n" + c + " start\n" +
		"The browser did not open by itself. Close this window and try again; if it still fails, run the line below in a terminal and paste the link it prints into your browser:\n" + c + " start"
}
