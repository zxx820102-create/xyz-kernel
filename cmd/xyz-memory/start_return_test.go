package main

import (
	"bytes"
	"runtime"
	"strings"
	"testing"
)

// testExe is an installed-program path in the form this OS uses.
func testExe(dir, name string) string {
	if runtime.GOOS == "windows" {
		return `C:\` + dir + `\` + name + ".exe"
	}
	return "/opt/" + dir + "/" + name
}

func TestWinCmdQuote(t *testing.T) {
	for in, want := range map[string]string{
		`C:\Tools\xyz.exe`:               `C:\Tools\xyz.exe`,
		`C:\my tools\xyz-memory.exe`:     `& 'C:\my tools\xyz-memory.exe'`,
		`D:\O'Neil\xyz-memory.exe`: `& 'D:\O''Neil\xyz-memory.exe'`,
	} {
		if got := winCmdQuote(in); got != want {
			t.Errorf("winCmdQuote(%q) = %q, want %q", in, got, want)
		}
	}
}

func fakeExecutable(t *testing.T, path string) {
	t.Helper()
	orig := executablePathFn
	t.Cleanup(func() { executablePathFn = orig })
	executablePathFn = func() (string, error) { return path, nil }
}

// PIT-S1221-01：start 打印的备份钥匙命令写裸名，装完 PATH 没生效时照抄就 command not found。
// 装好的程序（名字是 xyz-memory 或 xyz）打完整路径；go run、测试二进制这类临时程序不写临时路径。
func TestKeyNoticeUsesFullPath(t *testing.T) {
	for _, c := range []struct{ exe, cmd string }{
		{testExe("my tools", "xyz-memory"), cmdQuote(testExe("my tools", "xyz-memory"))},
		{testExe("tools", "xyz"), cmdQuote(testExe("tools", "xyz"))},
		{"/tmp/go-build123/exe/main", "xyz-memory"},
		{"relative/xyz-memory", "xyz-memory"},
	} {
		fakeExecutable(t, c.exe)
		if got := newKeyNotice("/k/owner.key"); !strings.Contains(got, "  "+c.cmd+" key-split --key '/k/owner.key'\n") {
			t.Errorf("exe %q: want command %q in:\n%s", c.exe, c.cmd, got)
		}
	}
}

// PIT-S1221-09：start 占着这个窗口，备份命令得另开窗口；关窗即停；下次回来再跑一次 start。（候选措辞）
func TestStartTellsWindowAndReturn(t *testing.T) {
	setTestHome(t)
	fakeExecutable(t, testExe("my tools", "xyz-memory"))
	var out bytes.Buffer
	_ = run([]string{"start", "--no-open", "--listen", "192.0.2.1:9"}, strings.NewReader(""), &out, false, false)
	s := out.String()
	for _, want := range []string{"这个窗口要一直开着", "另开一个终端窗口", "⌘N", "再运行一次 " + cmdQuote(testExe("my tools", "xyz-memory")) + " start", "Keep this window open"} {
		if !strings.Contains(s, want) {
			t.Errorf("start output must say %q:\n%s", want, s)
		}
	}
}

// PIT-S1221-09：401 页只教双击图标；用命令行的人没有图标。先教回终端再 start。（候选措辞）
func TestUnauthorizedPageTeachesTerminal(t *testing.T) {
	fakeExecutable(t, testExe("my tools", "xyz-memory"))
	got := studioUnauthorizedText()
	for _, want := range []string{"回到终端", cmdQuote(testExe("my tools", "xyz-memory")) + " start", "新链接", "Go back to the terminal", "new link"} {
		if !strings.Contains(got, want) {
			t.Errorf("401 text must say %q:\n%s", want, got)
		}
	}
	if i, j := strings.Index(got, "终端"), strings.Index(got, "双击"); i < 0 || (j >= 0 && i > j) {
		t.Errorf("terminal must come before the desktop icon:\n%s", got)
	}
}
