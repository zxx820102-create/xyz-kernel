package main

import (
	"os"
	"path/filepath"
	"strings"
)

// executablePathFn tells which program is running; tests replace it.
var executablePathFn = os.Executable

// cmdRef is how a hint names this program (PIT-S1221-01). A hint that says plain
// xyz-memory is "command not found" for anyone whose PATH has not caught up yet,
// so an installed program (named xyz-memory or xyz) is named by its full path.
// A temporary build (go run, a test binary) never leaks its temp path into a hint.
func cmdRef() string {
	p, err := executablePathFn()
	if err != nil || !filepath.IsAbs(p) {
		return "xyz-memory"
	}
	switch strings.TrimSuffix(strings.ToLower(filepath.Base(p)), ".exe") {
	case "xyz-memory", "xyz":
		return shellQuote(p)
	}
	return "xyz-memory"
}

// studioUnauthorizedText is the 401 page (候选措辞): it first sends the person back to the
// terminal where start printed the link, because most of them have no desktop icon.
func studioUnauthorizedText() string {
	c := cmdRef()
	return "没有登录：链接每次启动都会换新，旧链接用不了。请回到终端，再运行一次 " + c + " start，用它打印的新链接打开（用桌面图标的，再双击一次图标）。\n" +
		"Not signed in: the link changes every time Studio starts, so an old link stops working. Go back to the terminal, run " + c + " start again and open the new link it prints (if you use the desktop icon, double-click it again)."
}

// startKeepOpenNote (候选措辞) is printed before start begins serving: start holds this
// terminal window, so say so, say where to type other commands, and how to come back.
func startKeepOpenNote() string {
	c := cmdRef()
	return "\n这个窗口要一直开着：关掉它，记忆室就停了。要再敲别的命令（比如备份钥匙），请另开一个终端窗口（macOS：按 ⌘N）。\n" +
		"下次回来：再运行一次 " + c + " start（链接每次启动都会换新，旧链接过期后打不开）。\n" +
		"Keep this window open: closing it stops Studio. To type other commands (for example the key backup), open a second terminal window (macOS: ⌘N). Next time, run " + c + " start again (each start prints a new link; an old link stops working).\n\n"
}
