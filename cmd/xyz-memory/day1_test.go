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
	backups := func() []string {
		t.Helper()
		m, err := filepath.Glob(target + ".bak-*")
		if err != nil {
			t.Fatal(err)
		}
		return m
	}
	downloads := func() int {
		b, _ := os.ReadFile(filepath.Join(home, "calls"))
		return strings.Count(string(b), "download")
	}
	refused := func(what, out string, err error, before string) {
		t.Helper()
		exit, ok := err.(*exec.ExitError)
		if !ok || exit.ExitCode() <= 0 || !strings.Contains(out, "XYZ_INSTALL_DIR") || !strings.Contains(out, "--force") {
			t.Fatalf("%s: expected refusal naming --force and XYZ_INSTALL_DIR: %v, %s", what, err, out)
		}
		check(target, before)
		if b := backups(); len(b) != 0 {
			t.Fatalf("%s: refusal left backups %v", what, b)
		}
	}

	// An unrecognized program is refused, and the binary is never downloaded.
	const other = "#!/bin/sh\necho \"$*\" >> \"$HOME/calls\"\necho 'xyz 12.27.0'\n"
	write(target, other)
	out, err := install()
	refused("unrecognized", out, err, other)
	if !strings.Contains(out, "xyz 12.27.0") || !strings.Contains(out, "v1.0.0-test") {
		t.Errorf("refusal should show the existing and the new version: %s", out)
	}
	if n := downloads(); n != 1 {
		t.Errorf("refusal should fetch only SHA256SUMS.txt, got %d downloads", n)
	}

	// A build of this very CLI with a different file is refused too: the
	// installer cannot tell newer from older, so a source build is never
	// silently replaced by an older release.
	var version bytes.Buffer
	if err := run([]string{"--version"}, nil, &version, false, false); err != nil {
		t.Fatal(err)
	}
	known := "#!/bin/sh\ncat <<'VERSION'\n" + version.String() + "VERSION\n"
	write(target, known)
	out, err = install()
	refused("known version", out, err, known)
	if !strings.Contains(out, strings.TrimSpace(version.String())) {
		t.Errorf("refusal should show the existing version %q: %s", version.String(), out)
	}

	// --force replaces it, keeping the original byte for byte as .bak-<time>.
	if err := os.Chmod(target, 0700); err != nil {
		t.Fatal(err)
	}
	out, err = install("--force")
	if err != nil {
		t.Fatalf("forced install: %v, %s", err, out)
	}
	check(target, release)
	bak := backups()
	if len(bak) != 1 || !strings.Contains(out, bak[0]) {
		t.Fatalf("forced install should keep one backup and name it: %v, %s", bak, out)
	}
	check(bak[0], known)
	if fi, err := os.Stat(bak[0]); err != nil || fi.Mode().Perm() != 0700 {
		t.Fatalf("backup mode not preserved: %v %v", fi, err)
	}
	if err := os.Rename(bak[0], filepath.Join(home, "kept-backup")); err != nil {
		t.Fatal(err)
	}

	// Same file as the release: nothing to do, exit 0, binary not downloaded.
	write(filepath.Join(home, "calls"), "")
	old := time.Now().Add(-time.Hour).Truncate(time.Second)
	if err := os.Chtimes(target, old, old); err != nil {
		t.Fatal(err)
	}
	if out, err := install(); err != nil || !strings.Contains(out, "Already installed") {
		t.Fatalf("same file should be a no-op: %v, %s", err, out)
	}
	check(target, release)
	if fi, err := os.Stat(target); err != nil || !fi.ModTime().Equal(old) {
		t.Fatalf("same file was rewritten: %v %v", fi, err)
	}
	if n, b := downloads(), backups(); n != 1 || len(b) != 0 {
		t.Fatalf("same file: %d downloads, backups %v", n, b)
	}

	// A version probe that never exits does not hang the installer.
	hung := known + `echo "$*" >> "$HOME/calls"
trap '' TERM
while [ -d "$HOME" ]; do sleep 1; done
`
	write(filepath.Join(home, "calls"), "")
	write(target, hung)
	started := time.Now()
	out, err = install()
	refused("hung probe", out, err, hung)
	t.Logf("hung --version refused in %v", time.Since(started))

	// A different program can appear while the release is downloading,
	// even under --force: nothing is replaced and no backup is made.
	write(target, known)
	write(filepath.Join(home, "incoming"), other)
	if out, err := install("--force"); err == nil || !strings.Contains(out, "changed during download") {
		t.Errorf("replaced a changed target: %v, %s", err, out)
	}
	check(target, other)
	if b := backups(); len(b) != 0 {
		t.Fatalf("changed target left backups %v", b)
	}

	// --force permits replacement, never an unchecked download.
	write(filepath.Join(home, asset), "corrupt download")
	if out, err := install("--force"); err == nil || !strings.Contains(out, "SHA-256 mismatch") {
		t.Fatalf("bad checksum: %v, %s", err, out)
	}
	check(target, other)
	if b := backups(); len(b) != 0 {
		t.Fatalf("bad checksum left backups %v", b)
	}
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
	if _, vd, _, perr := prepareStartPaths(dir); err != nil || perr != nil || seal(filepath.Join(vd, "vol-test.xyze"), orig, raw) != nil {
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
	kp1, vd1, _, err := prepareStartPaths(base)
	if err != nil {
		t.Fatalf("prepareStartPaths 1: %v", err)
	}
	k1, err := loadKey(kp1)
	if err != nil {
		t.Fatal(err)
	}
	kp2, vd2, _, err := prepareStartPaths(base)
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
