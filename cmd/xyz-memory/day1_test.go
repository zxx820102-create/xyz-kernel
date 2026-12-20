package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestInstallGuard(t *testing.T) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		t.Skip("install.sh supports macOS and Linux")
	}
	home := t.TempDir()
	dir := filepath.Join(home, ".local", "bin")
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	write := func(path, data string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(data), 0755); err != nil {
			t.Fatal(err)
		}
	}
	check := func(path, want string) {
		t.Helper()
		if got, err := os.ReadFile(path); err != nil || string(got) != want {
			t.Fatalf("%s: got %q, %v, want %q", path, got, err, want)
		}
	}
	// Serve local release fixtures. Run the real checksum and install commands.
	write(filepath.Join(home, "curl"), `#!/bin/sh
set -eu
echo download >> "$HOME/calls"
if [ -f "$HOME/incoming" ]; then mv "$HOME/incoming" "$HOME/.local/bin/xyz-memory"; fi
while [ "$1" != -o ]; do shift; done
cp "$HOME/${2##*/}" "$2"
`)
	asset := "xyz-memory-" + runtime.GOOS + "-" + runtime.GOARCH
	const release = "#!/bin/sh\necho installed\n"
	write(filepath.Join(home, asset), release)
	write(filepath.Join(home, "SHA256SUMS.txt"), fmt.Sprintf("%x  %s\n", sha256.Sum256([]byte(release)), asset))
	install := func(flags ...string) (string, error) {
		t.Helper()
		// Bound the test itself, but never count its deadline as a refusal.
		ctx, cancel := context.WithTimeout(context.Background(), 9*time.Second)
		defer cancel()
		args := append([]string{filepath.Join("..", "..", "scripts", "install.sh")}, flags...)
		cmd := exec.CommandContext(ctx, "bash", args...)
		cmd.WaitDelay = time.Second
		cmd.Env = []string{"HOME=" + home, "TMPDIR=" + home, "XYZ_VERSION=v1.0.0-test", "PATH=" + home + ":" + os.Getenv("PATH")}
		out, err := cmd.CombinedOutput()
		if ctx.Err() != nil {
			t.Fatalf("installer failed to exit on its own: %v, %s", ctx.Err(), out)
		}
		return string(out), err
	}

	target := filepath.Join(dir, "xyz-memory")
	const other = "#!/bin/sh\necho \"$*\" >> \"$HOME/calls\"\necho 'xyz 12.27.0'\n"
	write(target, other)
	out, err := install()
	if err == nil || !strings.Contains(out, "XYZ_INSTALL_DIR") || !strings.Contains(out, "--force") {
		t.Errorf("expected refusal with both alternatives: %v, %s", err, out)
	}
	check(target, other)
	check(filepath.Join(home, "calls"), "--version\n")
	if out, err := install("--force"); err != nil {
		t.Fatalf("forced install: %v, %s", err, out)
	}
	check(target, release)

	// A successful version report from this CLI permits a normal upgrade.
	var version bytes.Buffer
	if err := run([]string{"--version"}, nil, &version, false, false); err != nil {
		t.Fatal(err)
	}
	known := "#!/bin/sh\ncat <<'VERSION'\n" + version.String() + "VERSION\n"
	write(target, known)
	if out, err := install(); err != nil {
		t.Fatalf("upgrade of %q: %v, %s", version.String(), err, out)
	}
	check(target, release)

	// Even a matching version line is insufficient if the probe never exits.
	// The temporary home disappears at test cleanup if the guard regresses.
	hung := known + `echo "$*" >> "$HOME/calls"
trap '' TERM
while [ -d "$HOME" ]; do sleep 1; done
`
	write(filepath.Join(home, "calls"), "")
	write(target, hung)
	started := time.Now()
	out, err = install()
	exit, ok := err.(*exec.ExitError)
	if !ok || exit.ExitCode() <= 0 || !strings.Contains(out, "XYZ_INSTALL_DIR") || !strings.Contains(out, "--force") {
		t.Fatalf("expected a timed-out probe to be refused: %v, %s", err, out)
	}
	check(target, hung)
	check(filepath.Join(home, "calls"), "--version\n")
	t.Logf("hung --version refused in %v (exit %d)", time.Since(started), exit.ExitCode())

	// A different program can appear while the release is downloading.
	write(target, known)
	write(filepath.Join(home, "incoming"), other)
	if out, err := install(); err == nil {
		t.Errorf("replaced a changed target: %s", out)
	}
	check(target, other)

	// --force permits replacement, never an unchecked download.
	write(filepath.Join(home, asset), "corrupt download")
	if out, err := install("--force"); err == nil || !strings.Contains(out, "SHA-256 mismatch") {
		t.Fatalf("bad checksum: %v, %s", err, out)
	}
	check(target, other)
}

func TestKeySplitAndRecover2Of3AllPairsAndErrors(t *testing.T) {
	dir := t.TempDir()
	keyPath := filepath.Join(dir, "owner.key")
	if err := initialize(keyPath); err != nil {
		t.Fatal(err)
	}
	orig, err := loadKey(keyPath)
	if err != nil {
		t.Fatal(err)
	}
	shares, err := splitKey2Of3(orig)
	if err != nil {
		t.Fatal(err)
	}
	for _, pair := range [][2]int{{0, 1}, {0, 2}, {1, 2}} {
		got, err := recoverKey2Of3(shares[pair[0]], shares[pair[1]])
		if err != nil || got != orig {
			t.Fatalf("pair %v recovery mismatch: err=%v", pair, err)
		}
	}
	// Duplicate or malformed shares must fail closed.
	for _, bad := range [][2]string{
		{shares[0], shares[0]},
		{"bad", shares[1]},
		{"9-" + strings.Repeat("a", 64), shares[1]},
		{"1-nothex", shares[1]},
		{shares[0], "bad"},
	} {
		if _, err := recoverKey2Of3(bad[0], bad[1]); err == nil {
			t.Fatalf("expected error for bad share pair %v", bad)
		}
	}

	// CLI key-split (refuses non-TTY, succeeds on TTY) + CLI key-recover roundtrip.
	var out bytes.Buffer
	if err := run([]string{"key-split", "--key", keyPath}, bytes.NewReader(nil), &out, false, false); err != errTTY {
		t.Fatalf("non-TTY key-split expected errTTY, got %v", err)
	}
	if err := run([]string{"key-split", "--key", keyPath}, bytes.NewReader(nil), &out, false, true); err != nil {
		t.Fatalf("TTY key-split: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 3 {
		t.Fatalf("expected 3 shares, got %q", out.String())
	}
	s1 := strings.TrimPrefix(lines[0], "share-1: ")
	s3 := strings.TrimPrefix(lines[2], "share-3: ")
	restoredPath := filepath.Join(dir, "restored.key")
	raw, err := encodeRows([]record{makeRecord("text", strings.Repeat("a", 64), "0", "user", "fictional note")})
	if _, vd, perr := prepareStartPaths(dir); err != nil || perr != nil || seal(filepath.Join(vd, "vol-test.xyze"), orig, raw) != nil {
		t.Fatalf("seal a volume for key-recover to verify against: %v", err)
	}
	if err := run([]string{"key-recover", "--key", restoredPath, "--s1", s1, "--s2", s3}, bytes.NewReader(nil), &out, false, false); err != nil {
		t.Fatalf("CLI key-recover: %v", err)
	}
	restored, err := loadKey(restoredPath)
	if err != nil || restored != orig {
		t.Fatalf("restored key mismatch: err=%v", err)
	}
	if err := run([]string{"key-recover", "--key", filepath.Join(dir, "bad.key"), "--s1", "bad", "--s2", s3}, bytes.NewReader(nil), &out, false, false); err == nil {
		t.Fatalf("expected error on bad CLI key-recover")
	}
}

func TestPrepareStartPathsIdempotentAndDirectChatGPTClaudeJSON(t *testing.T) {
	base := filepath.Join(t.TempDir(), "user-xyz")
	kp1, vd1, err := prepareStartPaths(base)
	if err != nil {
		t.Fatalf("prepareStartPaths 1: %v", err)
	}
	k1, err := loadKey(kp1)
	if err != nil {
		t.Fatal(err)
	}
	kp2, vd2, err := prepareStartPaths(base)
	if err != nil || kp1 != kp2 || vd1 != vd2 {
		t.Fatalf("prepareStartPaths 2: %v", err)
	}
	k2, err := loadKey(kp2)
	if err != nil || k1 != k2 {
		t.Fatalf("existing key must never be overwritten")
	}

	// Direct ChatGPT conversations.json parsing via parseDirectInput.
	cgJSON := `[{"title":"t1","mapping":{"n1":{"message":{"author":{"role":"user"},"content":{"parts":["hello from chatgpt"]}}},"n2":{"message":{"author":{"role":"assistant"},"content":{"parts":["hi back"]}}},"n3":{"message":{"author":{"role":"system"},"content":{"parts":["ignored"]}}}}}]`
	cgRows, err := parseDirectInput("text", "conversations.json", []byte(cgJSON))
	if err != nil || len(cgRows) != 2 || cgRows[0]["source"] != "chatgpt" {
		t.Fatalf("chatgpt direct parse: %+v %v", cgRows, err)
	}

	// Direct Claude conversations.json parsing (both content blocks and legacy text field).
	clJSON := `{"chat_messages":[{"sender":"human","content":[{"type":"text","text":"hello claude"}]},{"sender":"assistant","text":"warm reply"},{"sender":"system","text":"skip"}]}`
	clRows, err := parseDirectInput("text", "claude.json", []byte(clJSON))
	if err != nil || len(clRows) != 2 || clRows[0]["source"] != "claude" {
		t.Fatalf("claude direct parse: %+v %v", clRows, err)
	}
}
