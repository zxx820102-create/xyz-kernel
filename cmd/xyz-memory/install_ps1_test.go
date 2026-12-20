package main

import (
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// TestInstallPS1 runs scripts/install.ps1 the way "irm … | iex" does (the script
// text through Invoke-Expression) against a fake local release. Windows only:
// the CI matrix runs it on windows-latest.
func TestInstallPS1(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("install.ps1 is for Windows")
	}
	ps, err := exec.LookPath("powershell")
	if err != nil {
		t.Skip("Windows PowerShell not found")
	}
	script, err := filepath.Abs(filepath.Join("..", "..", "scripts", "install.ps1"))
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	write := func(path, data string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(data), 0644); err != nil {
			t.Fatal(err)
		}
	}
	fileURL := func(p string) string { return "file:///" + filepath.ToSlash(p) }
	const tag = "v1.0.0-test.1"
	const release = "MZ fake xyz-memory"
	assets := []string{"xyz-memory-windows-amd64.exe", "xyz-memory-windows-arm64.exe"}
	mirror := filepath.Join(root, "mirror")
	var sums strings.Builder
	for _, a := range assets {
		write(filepath.Join(mirror, tag, a), release)
		fmt.Fprintf(&sums, "%x  %s\n", sha256.Sum256([]byte(release)), a)
	}
	write(filepath.Join(mirror, tag, "SHA256SUMS.txt"), sums.String())
	write(filepath.Join(root, "releases.json"), `[{"tag_name":"`+tag+`","body":"x"}]`)
	srv := httptest.NewServer(http.FileServer(http.Dir(mirror))) // binds 127.0.0.1
	defer srv.Close()

	run := func(local string, env ...string) (string, error) {
		t.Helper()
		cmd := exec.Command(ps, "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-Command",
			"Get-Content -Raw -Encoding UTF8 -LiteralPath '"+script+"' | Invoke-Expression")
		cmd.Env = append(envWithoutPSModulePath(), append([]string{"LOCALAPPDATA=" + local, "XYZ_INSTALL_DIR=",
			"XYZ_VERSION=", "XYZ_FORCE=", "XYZ_API_URL=" + fileURL(filepath.Join(root, "releases.json"))}, env...)...)
		out, err := cmd.CombinedOutput()
		return string(out), err
	}
	for i, base := range []string{fileURL(mirror), srv.URL} {
		local := filepath.Join(root, fmt.Sprintf("local-%d", i))
		out, err := run(local, "XYZ_BASE_URL="+base)
		target := filepath.Join(local, "Programs", "xyz-memory", "xyz-memory.exe")
		if got, rerr := os.ReadFile(target); err != nil || rerr != nil || string(got) != release {
			t.Fatalf("via %s: install failed: %v %v\n%s", base, err, rerr, out)
		}
		for _, want := range []string{tag, "xyz-memory start", "Verified"} {
			if !strings.Contains(out, want) {
				t.Errorf("via %s: output lacks %q:\n%s", base, want, out)
			}
		}
	}

	// Existing file: identical → no-op; different → refused untouched;
	// XYZ_FORCE=1 → replaced, original kept byte for byte as .bak-<time>.
	local0 := filepath.Join(root, "local-0")
	target := filepath.Join(local0, "Programs", "xyz-memory", "xyz-memory.exe")
	backups := func() []string {
		m, _ := filepath.Glob(target + ".bak-*")
		return m
	}
	if out, err := run(local0, "XYZ_BASE_URL="+fileURL(mirror)); err != nil || !strings.Contains(out, "Already installed") || len(backups()) != 0 {
		t.Fatalf("second run should change nothing: %v %v\n%s", err, backups(), out)
	}
	const older = "MZ some other xyz-memory build"
	write(target, older)
	out, err := run(local0, "XYZ_BASE_URL="+fileURL(mirror))
	if got, _ := os.ReadFile(target); err == nil || !strings.Contains(out, "XYZ_FORCE") || string(got) != older || len(backups()) != 0 {
		t.Fatalf("different existing file was not refused untouched: %v %v\n%s", err, backups(), out)
	}
	out, err = run(local0, "XYZ_BASE_URL="+fileURL(mirror), "XYZ_FORCE=1")
	bak := backups()
	if got, _ := os.ReadFile(target); err != nil || string(got) != release || len(bak) != 1 || !strings.Contains(out, filepath.Base(bak[0])) {
		t.Fatalf("XYZ_FORCE=1 should replace and keep one backup: %v %v\n%s", err, bak, out)
	}
	if got, _ := os.ReadFile(bak[0]); string(got) != older {
		t.Fatalf("backup differs from the original: %q", got)
	}

	// Flip one byte of every download: stop, install nothing.
	for _, a := range assets {
		write(filepath.Join(mirror, tag, a), "MZ fake xyz-memorz")
	}
	local := filepath.Join(root, "local-tampered")
	out, err = run(local, "XYZ_BASE_URL="+srv.URL, "XYZ_VERSION="+tag, "XYZ_API_URL=file:///nonexistent")
	if err == nil || !strings.Contains(out, "SHA-256 mismatch") {
		t.Fatalf("tampered download was not refused: %v\n%s", err, out)
	}
	if _, serr := os.Stat(filepath.Join(local, "Programs", "xyz-memory", "xyz-memory.exe")); !os.IsNotExist(serr) {
		t.Fatalf("tampered download left a file behind: %v", serr)
	}
}

// envWithoutPSModulePath drops PSModulePath: when go test is started from
// PowerShell 7, the inherited path makes Windows PowerShell 5.1 miss its own
// built-in modules, which no real "powershell" window has.
func envWithoutPSModulePath() []string {
	var env []string
	for _, kv := range os.Environ() {
		if !strings.HasPrefix(strings.ToUpper(kv), "PSMODULEPATH=") {
			env = append(env, kv)
		}
	}
	return env
}
