package main

import (
	"context"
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
	"time"
)

// TestInstallOneLiner runs scripts/install.sh the way the one-line command does
// (script text on stdin of sh), against a fake release served from local files
// and from a loopback-only HTTP server. No network is used.
func TestInstallOneLiner(t *testing.T) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		t.Skip("install.sh supports macOS and Linux")
	}
	if _, err := exec.LookPath("curl"); err != nil {
		t.Skip("curl not installed")
	}
	script, err := os.ReadFile(filepath.Join("..", "..", "scripts", "install.sh"))
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	write := func(path, data string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(data), 0755); err != nil {
			t.Fatal(err)
		}
	}
	const tag = "v1.0.0-test.1"
	asset := "xyz-memory-" + runtime.GOOS + "-" + runtime.GOARCH
	const release = "#!/bin/sh\necho 'xyz-memory v1.0.0-test.1 (github.com/zxx820102-create/xyz-kernel)'\n"
	mirror := filepath.Join(root, "mirror")
	write(filepath.Join(mirror, tag, asset), release)
	write(filepath.Join(mirror, tag, "SHA256SUMS.txt"), fmt.Sprintf("%x  %s\n", sha256.Sum256([]byte(release)), asset))
	// Compact JSON; the body quotes a fake tag_name that must not be picked up.
	write(filepath.Join(root, "releases.json"), `[{"url":"x","tag_name":"`+tag+`","body":"a,\"tag_name\":\"v6.6.6\""}]`)
	srv := httptest.NewServer(http.FileServer(http.Dir(mirror))) // binds 127.0.0.1
	defer srv.Close()

	run := func(shell, home string, env ...string) (string, error) {
		t.Helper()
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, shell)
		cmd.Stdin = strings.NewReader(string(script))
		// UTF-8 locale on purpose: bash 3.2 (/bin/sh on macOS) reads an unbraced
		// variable right before a CJK mark as part of the name, and set -u then aborts.
		cmd.Env = append([]string{"HOME=" + home, "TMPDIR=" + root, "SHELL=/bin/zsh", "LC_ALL=en_US.UTF-8", "PATH=" + os.Getenv("PATH"),
			"XYZ_API_URL=file://" + filepath.Join(root, "releases.json")}, env...)
		out, err := cmd.CombinedOutput()
		if ctx.Err() != nil {
			t.Fatalf("installer did not exit: %s", out)
		}
		return string(out), err
	}
	shells := []string{"sh"}
	if _, err := exec.LookPath("dash"); err == nil {
		shells = append(shells, "dash") // catches bash-only syntax even where sh is bash
	}
	for i, shell := range shells {
		for j, base := range []string{"file://" + mirror, srv.URL} {
			home := filepath.Join(root, fmt.Sprintf("home-%d-%d", i, j))
			out, err := run(shell, home, "XYZ_BASE_URL="+base)
			target := filepath.Join(home, ".local", "bin", "xyz-memory")
			if got, rerr := os.ReadFile(target); err != nil || rerr != nil || string(got) != release {
				t.Fatalf("%s via %s: install failed: %v %v\n%s", shell, base, err, rerr, out)
			}
			for _, want := range []string{tag, "xyz-memory start", ".zshrc", "Verified"} {
				if !strings.Contains(out, want) {
					t.Errorf("%s via %s: output lacks %q:\n%s", shell, base, want, out)
				}
			}
		}
	}

	// Running the one-liner again changes nothing and still succeeds.
	home := filepath.Join(root, "home-0-0")
	if out, err := run("sh", home, "XYZ_BASE_URL=file://"+mirror); err != nil || !strings.Contains(out, "Already installed") {
		t.Fatalf("second run: %v\n%s", err, out)
	}
	if m, _ := filepath.Glob(filepath.Join(home, ".local", "bin", "xyz-memory.bak-*")); len(m) != 0 {
		t.Fatalf("second run left backups %v", m)
	}

	// XYZ_VERSION wins over the latest-release lookup, which must not be consulted.
	home = filepath.Join(root, "home-pinned")
	if out, err := run("sh", home, "XYZ_BASE_URL=file://"+mirror, "XYZ_VERSION="+tag, "XYZ_API_URL=file:///nonexistent"); err != nil {
		t.Fatalf("pinned version: %v\n%s", err, out)
	}

	// Flip one byte of the download: the installer must stop and install nothing.
	bad := []byte(release)
	bad[len(bad)-2] ^= 1
	write(filepath.Join(mirror, tag, asset), string(bad))
	home = filepath.Join(root, "home-tampered")
	out, err := run("sh", home, "XYZ_BASE_URL="+srv.URL)
	if err == nil || !strings.Contains(out, "SHA-256 mismatch") || !strings.Contains(out, "校验失败") {
		t.Fatalf("tampered download was not refused: %v\n%s", err, out)
	}
	if _, serr := os.Lstat(filepath.Join(home, ".local", "bin", "xyz-memory")); !os.IsNotExist(serr) {
		t.Fatalf("tampered download left a file behind: %v", serr)
	}

	// A platform the release lacks fails clearly and points to building from source.
	if asset != "xyz-memory-linux-arm64" {
		shim := filepath.Join(root, "shim")
		write(filepath.Join(shim, "uname"), "#!/bin/sh\ncase \"$1\" in -s) echo Linux;; -m) echo aarch64;; esac\n")
		home = filepath.Join(root, "home-arm")
		out, err = run("sh", home, "XYZ_BASE_URL=file://"+mirror, "PATH="+shim+":"+os.Getenv("PATH"))
		if err == nil || !strings.Contains(out, "xyz-memory-linux-arm64 not found") || !strings.Contains(out, "go install") {
			t.Fatalf("missing platform: %v\n%s", err, out)
		}
	}

	// Plain http to a non-loopback host is refused before any download.
	out, err = run("sh", filepath.Join(root, "home-http"), "XYZ_BASE_URL=http://example.invalid/x")
	if err == nil || !strings.Contains(out, "XYZ_BASE_URL") {
		t.Fatalf("non-loopback http accepted: %v\n%s", err, out)
	}
}
