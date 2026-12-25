package main

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
)

// The desktop icon behind the Studio button (macOS, Windows, Linux). It is written only
// when the person presses the button, never over an existing file, and holds one fixed
// command: no token, no key. The name on the desktop is candidate wording (候选措辞).

// Icon states sent to the page. iconNone hides the button: there is nothing to offer.
const (
	iconNone   = "none"
	iconAbsent = "absent" // can be placed
	iconReady  = "ready"  // ours, starts this very program
	iconOld    = "old"    // ours, but the program has moved since
	iconTaken  = "taken"  // something else has this name: hands off
	iconTemp   = "temp"   // the program runs from a place that will be gone tomorrow
)

var iconMu sync.Mutex

// iconRemoved: the icon was taken away while this program runs, so the closing words must
// not send the person back to it.
var iconRemoved atomic.Bool

// desktopDirFn finds the desktop folder; tests replace it.
var desktopDirFn = desktopDir

// desktopIcon is the file for goos: its name and its whole content.
// configHome is Linux only: XDG_CONFIG_HOME when the person set one, because an icon does
// not see variables set in a shell and would otherwise open another, empty vault.
func desktopIcon(goos, exe, configHome string) (name, body string) {
	switch goos {
	case "darwin":
		return launcherFileName, launcherScript(exe)
	case "windows":
		// chcp switches cmd.exe to UTF-8 for the next lines, so a user folder named in Chinese works.
		return launcherBaseName + ".bat", "@echo off\r\nsetlocal DisableDelayedExpansion\r\nchcp 65001 >nul\r\nset " + launcherEnv + "=1\r\n\"" +
			strings.ReplaceAll(exe, "%", "%%") + "\" start\r\nif errorlevel 1 pause\r\n"
	}
	env := "env " + launcherEnv + "=1 "
	if configHome != "" {
		env += desktopExecQuote("XDG_CONFIG_HOME="+configHome) + " "
	}
	return launcherBaseName + ".desktop", "[Desktop Entry]\nType=Application\nName=" + launcherBaseName + "\nExec=" + env +
		desktopExecQuote(exe) + " start\nTerminal=true\nCategories=Utility;\n"
}

// desktopExecQuote quotes one argument of Exec= (Desktop Entry spec): escaped once for the
// quoted argument, then every backslash once more for the key file, and % doubled.
func desktopExecQuote(s string) string {
	q := strings.NewReplacer(`\`, `\\`, `"`, `\"`, "`", "\\`", "$", `\$`).Replace(s)
	return `"` + strings.NewReplacer(`\`, `\\`, "%", "%%").Replace(q) + `"`
}

// ownIcon reports whether body is an icon we wrote, whatever program path it holds.
func ownIcon(goos, body string) bool {
	_, probe := desktopIcon(goos, "\x00", "")
	head, tail, _ := strings.Cut(probe, "\x00")
	mid := strings.TrimSuffix(strings.TrimPrefix(body, head), tail)
	return len(mid) == len(body)-len(head)-len(tail) && !strings.ContainsAny(mid, "\r\n")
}

// temporaryProgram: a program run from a temp folder (go run, an app opened inside a zip,
// macOS running a freshly downloaded app from a random folder) is gone tomorrow.
func temporaryProgram(exe string) bool {
	if r, err := filepath.EvalSymlinks(exe); err == nil {
		exe = r
	}
	roots := []string{os.TempDir()}
	if runtime.GOOS != "windows" {
		roots = append(roots, "/tmp") // TMPDIR may point elsewhere
	}
	for _, tmp := range roots {
		if r, err := filepath.EvalSymlinks(tmp); err == nil {
			roots = append(roots, r) // on macOS /tmp is a link to /private/tmp
		}
	}
	for _, tmp := range roots {
		if rel, err := filepath.Rel(tmp, exe); err == nil && filepath.IsLocal(rel) {
			return true
		}
	}
	// go run starts the program from its build cache.
	return strings.HasPrefix(exe, "/private/var/folders/") || strings.Contains(filepath.ToSlash(exe), "/go-build")
}

// planIcon says where the icon goes and what it holds, or why there is none to offer.
func planIcon(vaultDir string) (path, body, state string) {
	// The icon runs a bare start, which opens the default vault; from any other vault it
	// would lead the person into an empty room.
	exe, err := resolvedExecutable(executablePathFn)()
	configHome := ""
	if runtime.GOOS != "darwin" && runtime.GOOS != "windows" {
		configHome = os.Getenv("XDG_CONFIG_HOME")
		if strings.Contains(exe, "=") {
			return "", "", iconNone // env in the Exec line would take the path for a setting
		}
	}
	if !mcpDefaultVault(vaultDir) || err != nil || !filepath.IsAbs(exe) || strings.ContainsAny(exe+configHome, "\r\n") {
		return "", "", iconNone
	}
	if temporaryProgram(exe) {
		return "", "", iconTemp
	}
	desk := desktopDirFn()
	if fi, err := os.Stat(desk); err != nil || !fi.IsDir() {
		return "", "", iconNone
	}
	name, body := desktopIcon(runtime.GOOS, exe, configHome)
	path = filepath.Join(desk, name)
	return path, body, iconStateAt(path, body)
}

// iconStateAt looks at what is on the desktop under our name. The file is only opened when
// it exists, so looking never makes macOS ask for access to the desktop.
func iconStateAt(path, body string) string {
	fi, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return iconAbsent
	}
	if err != nil || !fi.Mode().IsRegular() || fi.Size() > 64<<10 {
		return iconTaken
	}
	got, err := os.ReadFile(path)
	switch {
	case err != nil:
		return iconTaken
	case string(got) == body:
		return iconReady
	case ownIcon(runtime.GOOS, string(got)):
		return iconOld
	}
	return iconTaken
}

// changeIcon does what the person pressed. It adds only where nothing is, and removes only
// a file we wrote; anything else is left as it is and the state says so.
func changeIcon(vaultDir, action string) (string, error) {
	iconMu.Lock() // a double press must not see the file half written
	defer iconMu.Unlock()
	path, body, state := planIcon(vaultDir)
	var err error
	switch {
	case action == "add" && state == iconAbsent:
		err = createDesktopFile(path, body)
	case action == "remove" && (state == iconReady || state == iconOld):
		if err = os.Remove(path); err == nil {
			iconRemoved.Store(true)
		}
	default:
		return state, nil
	}
	return iconStateAt(path, body), err
}

// createDesktopFile never overwrites: an existing file of that name is fs.ErrExist.
func createDesktopFile(path, body string) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o755)
	if err != nil {
		return err
	}
	_, err = f.WriteString(body)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		_ = os.Remove(path) // half written, and created by us a moment ago
	}
	return err
}

var xdgDesktopLine = regexp.MustCompile(`(?m)^\s*XDG_DESKTOP_DIR="(\$HOME)?(/[^"]*)"`)

// xdgDesktop reads the desktop folder from user-dirs.dirs (a Chinese Linux calls it 桌面).
// A desktop set to the home folder itself means the person has none: "".
func xdgDesktop(conf, home string) string {
	m := xdgDesktopLine.FindStringSubmatch(conf)
	if m == nil {
		return filepath.Join(home, "Desktop")
	}
	p := filepath.Clean(m[2])
	if m[1] != "" {
		p = filepath.Join(home, m[2])
	}
	if p == filepath.Clean(home) {
		return ""
	}
	return p
}
