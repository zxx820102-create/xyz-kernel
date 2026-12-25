package main

import (
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// The three icon files, byte for byte. macOS and Windows are pinned here because the walk
// with a real double-click was only done on Linux.
func TestDesktopIconContents(t *testing.T) {
	for _, c := range []struct{ goos, exe, cfg, name, body string }{
		{"darwin", "/Apps/an li/it's/xyz-memory", "", "星际疗愈（内测）.command",
			"#!/bin/sh\nXYZ_MEMORY_LAUNCHER=1 exec '/Apps/an li/it'\\''s/xyz-memory' start\n"},
		{"windows", `D:\李 100%\xyz-memory.exe`, "", "星际疗愈（内测）.bat",
			"@echo off\r\nsetlocal DisableDelayedExpansion\r\nchcp 65001 >nul\r\nset XYZ_MEMORY_LAUNCHER=1\r\n\"D:\\李 100%%\\xyz-memory.exe\" start\r\nif errorlevel 1 pause\r\n"},
		{"linux", "/opt/an li/xyz-memory", "", "星际疗愈（内测）.desktop",
			"[Desktop Entry]\nType=Application\nName=星际疗愈（内测）\nExec=env XYZ_MEMORY_LAUNCHER=1 \"/opt/an li/xyz-memory\" start\nTerminal=true\nCategories=Utility;\n"},
		{"linux", "/o/xyz", "/my cfg", "星际疗愈（内测）.desktop",
			"[Desktop Entry]\nType=Application\nName=星际疗愈（内测）\nExec=env XYZ_MEMORY_LAUNCHER=1 \"XDG_CONFIG_HOME=/my cfg\" \"/o/xyz\" start\nTerminal=true\nCategories=Utility;\n"},
	} {
		name, body := desktopIcon(c.goos, c.exe, c.cfg)
		if name != c.name || body != c.body {
			t.Errorf("%s icon:\n%q\n%q\nwant\n%q\n%q", c.goos, name, body, c.name, c.body)
		}
		if !ownIcon(c.goos, body) || ownIcon(c.goos, body+"x") || ownIcon(c.goos, "mine") || ownIcon(c.goos, "") {
			t.Errorf("%s: an icon we wrote must be told apart from any other file", c.goos)
		}
	}
	// Desktop Entry spec: a literal $ inside the quotes is written \\$, a backslash \\\\, a percent %%.
	if got, want := desktopExecQuote(`/a$b\c%d"e`), `"/a\\$b\\\\c%%d\\"e"`; got != want {
		t.Errorf("Exec quoting: %s, want %s", got, want)
	}
}

func TestXDGDesktop(t *testing.T) {
	for conf, want := range map[string]string{
		"":                                 "/h/an/Desktop",
		"# XDG_DESKTOP_DIR=\"$HOME/no\"\n": "/h/an/Desktop",
		"XDG_MUSIC_DIR=\"$HOME/m\"\nXDG_DESKTOP_DIR=\"$HOME/桌面\"\n": "/h/an/桌面",
		"XDG_DESKTOP_DIR=\"/data/desk\"\n":                          "/data/desk",
		"XDG_DESKTOP_DIR=\"$HOME/\"\n":                              "", // the person has no desktop folder
	} {
		if got := xdgDesktop(conf, "/h/an"); filepath.ToSlash(got) != want {
			t.Errorf("xdgDesktop(%q) = %q, want %q", conf, got, want)
		}
	}
}

// iconRoom is a made-up installed program, its default vault and an empty desktop.
func iconRoom(t *testing.T) (vault, desk string) {
	t.Helper()
	setTestHome(t)
	fakeExecutable(t, testExe("my tools", "xyz-memory"))
	desk = t.TempDir()
	old := desktopDirFn
	t.Cleanup(func() { desktopDirFn = old })
	desktopDirFn = func() string { return desk }
	base, err := defaultMemoryDir()
	if err != nil {
		t.Fatal(err)
	}
	return filepath.Join(base, "vault"), desk
}

func wantIcon(t *testing.T, vault, action, want string) {
	t.Helper()
	got, err := changeIcon(vault, action)
	if got != want || err != nil {
		t.Fatalf("%q: state %q, %v; want %q", action, got, err, want)
	}
}

func TestIconAddRemove(t *testing.T) {
	vault, desk := iconRoom(t)
	files := func() (n int) {
		e, _ := os.ReadDir(desk)
		return len(e)
	}
	wantIcon(t, vault, "", iconAbsent)
	if files() != 0 {
		t.Fatal("looking must not write to the desktop")
	}
	wantIcon(t, vault, "add", iconReady)
	wantIcon(t, vault, "add", iconReady)
	path, body, _ := planIcon(vault)
	if fi, err := os.Stat(path); err != nil || files() != 1 || (runtime.GOOS != "windows" && fi.Mode().Perm()&0o100 == 0) {
		t.Fatalf("one file that can be started: %v %v", fi, err)
	}
	// The program moved: the icon is still ours, is not silently rewritten, and can be taken away.
	fakeExecutable(t, testExe("elsewhere", "xyz-memory"))
	wantIcon(t, vault, "add", iconOld)
	if b, _ := os.ReadFile(path); string(b) != body {
		t.Fatal("an old icon was rewritten without being asked")
	}
	wantIcon(t, vault, "remove", iconAbsent)
	wantIcon(t, vault, "remove", iconAbsent)

	// Someone else's file of that name: neither overwritten nor removed.
	if err := os.WriteFile(path, []byte("mine"), 0o600); err != nil {
		t.Fatal(err)
	}
	wantIcon(t, vault, "add", iconTaken)
	wantIcon(t, vault, "remove", iconTaken)
	if b, _ := os.ReadFile(path); string(b) != "mine" {
		t.Fatal("someone else's file was touched")
	}
	// A link of that name is not ours either, even when it leads to an icon we wrote.
	kept := filepath.Join(t.TempDir(), "kept")
	if os.Remove(path) != nil || os.WriteFile(kept, []byte(body), 0o600) != nil {
		t.Fatal("setup")
	}
	if err := os.Symlink(kept, path); err != nil {
		t.Skip("no symlinks here")
	}
	wantIcon(t, vault, "add", iconTaken)
	wantIcon(t, vault, "remove", iconTaken)
	if _, err := os.Lstat(path); err != nil {
		t.Fatal("someone else's link was removed")
	}
}

// Presses at the same moment: one icon, and everyone is told it is ready.
func TestIconDoublePress(t *testing.T) {
	vault, _ := iconRoom(t)
	h := newStudioHandler(vault, [32]byte{7}, iconTok)
	const presses = 8
	for round := range 200 {
		got, look, together := make(chan string, presses), make(chan string, presses), make(chan struct{})
		for range presses {
			go func() { <-together; s, err := changeIcon(vault, "add"); got <- fmt.Sprint(s, err) }()
			go func() { <-together; look <- iconRequest(h, http.MethodGet, "/api/desktop-icon", "", nil).Body.String() }()
		}
		close(together)
		for range presses {
			if s := <-got; s != iconReady+"<nil>" {
				t.Fatalf("round %d: %s", round, s)
			}
			if s := <-look; strings.Contains(s, iconTaken) {
				t.Fatalf("round %d: a look during a press says %s", round, s)
			}
		}
		wantIcon(t, vault, "remove", iconAbsent)
	}
}

// XDG_CONFIG_HOME goes into the Linux icon: without it the icon opens another, empty vault.
func TestIconKeepsConfigHome(t *testing.T) {
	if runtime.GOOS == "windows" || runtime.GOOS == "darwin" {
		t.Skip("Linux only")
	}
	vault, _ := iconRoom(t)
	if _, body, _ := planIcon(vault); !strings.Contains(body, "XDG_CONFIG_HOME="+os.Getenv("XDG_CONFIG_HOME")) {
		t.Fatalf("the icon forgets where the memories are: %q", body)
	}
}

// No icon is offered where it could not work: another vault, no desktop, a temporary program.
func TestIconNotOffered(t *testing.T) {
	vault, desk := iconRoom(t)
	wantIcon(t, t.TempDir(), "add", iconNone)
	desktopDirFn = func() string { return filepath.Join(desk, "gone") }
	wantIcon(t, vault, "add", iconNone)
	desktopDirFn = func() string { return desk }
	bad := []string{testExe("line\nbreak", "xyz-memory")}
	if runtime.GOOS != "windows" && runtime.GOOS != "darwin" {
		bad = append(bad, "/opt/a=b/xyz-memory") // env would read it as a setting
	}
	for _, exe := range bad {
		fakeExecutable(t, exe)
		wantIcon(t, vault, "add", iconNone)
	}
	// A real file: macOS and Windows spell the temp folder in two ways, and only a real path resolves.
	tmpExe := filepath.Join(t.TempDir(), "xyz-memory")
	if err := os.WriteFile(tmpExe, nil, 0o755); err != nil {
		t.Fatal(err)
	}
	fakeExecutable(t, tmpExe)
	wantIcon(t, vault, "add", iconTemp)
	t.Setenv("TMPDIR", filepath.Join(desk, "elsewhere")) // /tmp stays temporary all the same
	for _, exe := range []string{"/private/var/folders/ab/cd/X/9F/d/XYZ.app/Contents/MacOS/xyz-memory", "/tmp/dl/xyz-memory", "/an/Library/Caches/go-build/ab/abc-d/xyz-memory"} {
		if !filepath.IsAbs(exe) {
			continue // the macOS path, on Windows
		}
		fakeExecutable(t, exe)
		wantIcon(t, vault, "add", iconTemp)
	}
	if e, _ := os.ReadDir(desk); len(e) != 0 {
		t.Fatalf("something was written: %v", e)
	}
}

// The macOS script and the Linux Exec line really run the program they name, awkward path included.
func TestIconRunsProgram(t *testing.T) {
	sh, err := exec.LookPath("sh")
	if err != nil || runtime.GOOS == "windows" {
		t.Skip("needs a POSIX shell")
	}
	dir := filepath.Join(t.TempDir(), "it's 100% $HOME 记忆")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	exe := filepath.Join(dir, "xyz-memory")
	if err := os.WriteFile(exe, []byte("#!/bin/sh\necho \"$XYZ_MEMORY_LAUNCHER $1 $#\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	name, body := desktopIcon("darwin", exe, "")
	icon := filepath.Join(t.TempDir(), name)
	if err := createDesktopFile(icon, body); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command(sh, icon).CombinedOutput(); err != nil || strings.TrimSpace(string(out)) != "1 start 1" {
		t.Fatalf("macOS icon ran %q, %v", out, err)
	}
	gio, err := exec.LookPath("gio")
	if err != nil {
		t.Log("no gio here: the Linux icon was not started by a real launcher")
		return
	}
	mark := filepath.Join(dir, "ran")
	if err := os.WriteFile(exe, []byte("#!/bin/sh\necho \"$XYZ_MEMORY_LAUNCHER $1 $#\" > "+shellQuote(mark)+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	_, body = desktopIcon("linux", exe, "")
	icon = filepath.Join(t.TempDir(), "x.desktop")
	// Terminal=true needs a terminal program on screen; the quoting is what is tested here.
	if err := createDesktopFile(icon, strings.Replace(body, "Terminal=true", "Terminal=false", 1)); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command(gio, "launch", icon).CombinedOutput(); err != nil {
		t.Fatalf("gio launch: %v %s", err, out)
	}
	for i := 0; i < 50; i++ {
		if b, _ := os.ReadFile(mark); strings.TrimSpace(string(b)) == "1 start 1" {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatal("the Linux icon did not start the program")
}
