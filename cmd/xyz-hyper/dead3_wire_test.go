package main

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// DEAD3: the capsule CLI entries (unpack default form, branch --forget, pack-private,
// verify-private) are driven through main() in a child process, exactly as a user types them.

func TestDEAD3CLIHelper(t *testing.T) {
	raw := os.Getenv("XYZ_TEST_DEAD3_ARGS")
	if raw == "" {
		t.Skip("helper process only")
	}
	os.Args = append([]string{"xyz-hyper"}, strings.Split(raw, "\x1f")...)
	main()
}

// runHyper runs `xyz-hyper <args...>` and returns stdout, stderr and the exit code.
func runHyper(t *testing.T, args ...string) (string, string, int) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestDEAD3CLIHelper$")
	cmd.Env = append(os.Environ(), "XYZ_TEST_DEAD3_ARGS="+strings.Join(args, "\x1f"), "HOME="+t.TempDir())
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	code := 0
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		code = exit.ExitCode()
	} else if err != nil {
		t.Fatalf("run %v: %v", args, err)
	}
	return stdout.String(), stderr.String(), code
}

func dead3Capsule(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	src := t.TempDir()
	gitIn(t, src, "init", "-q")
	if err := os.MkdirAll(filepath.Join(src, "secret"), 0o755); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{"a.txt": "alpha", "secret/b.txt": "beta"} {
		if err := os.WriteFile(filepath.Join(src, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	gitIn(t, src, "add", ".")
	out := filepath.Join(t.TempDir(), "in.xyz")
	if _, se, code := runHyper(t, "pack", src, out); code != 0 {
		t.Fatalf("pack failed code=%d stderr=%s", code, se)
	}
	return out
}

func TestDEAD3UnpackDefaultNeverOverwrites(t *testing.T) {
	capsule := dead3Capsule(t)
	dest := filepath.Join(t.TempDir(), "out")
	if _, se, code := runHyper(t, "unpack", capsule, "main", dest); code != 0 {
		t.Fatalf("first unpack: code=%d %s", code, se)
	}
	if err := os.WriteFile(filepath.Join(dest, "a.txt"), []byte("EDITED"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, se, code := runHyper(t, "unpack", capsule, "main", dest); code != 1 || !strings.Contains(se, "ERR_UNPACK_EXISTS") {
		t.Fatalf("default unpack must refuse to overwrite: code=%d stderr=%s", code, se)
	}
	if b, _ := os.ReadFile(filepath.Join(dest, "a.txt")); string(b) != "EDITED" {
		t.Fatalf("existing file was touched: %q", b)
	}
	if _, se, code := runHyper(t, "unpack", capsule, "main", dest, "--overwrite"); code != 0 {
		t.Fatalf("--overwrite unpack: code=%d %s", code, se)
	}
	if b, _ := os.ReadFile(filepath.Join(dest, "a.txt")); string(b) != "alpha" {
		t.Fatalf("--overwrite did not restore: %q", b)
	}
}

func TestDEAD3BranchForgetWhitesOutOnlyInNewBranch(t *testing.T) {
	capsule := dead3Capsule(t)
	if so, se, code := runHyper(t, "branch", capsule, "main", "forgetful", "alice", "--forget", "secret/b.txt"); code != 0 {
		t.Fatalf("branch --forget: code=%d out=%s err=%s", code, so, se)
	}
	forgot := filepath.Join(t.TempDir(), "forgot")
	if _, se, code := runHyper(t, "unpack", capsule, "forgetful", forgot); code != 0 {
		t.Fatalf("unpack forgetful: %d %s", code, se)
	}
	if _, err := os.Stat(filepath.Join(forgot, "a.txt")); err != nil {
		t.Fatalf("kept file missing in new branch: %v", err)
	}
	if _, err := os.Stat(filepath.Join(forgot, "secret", "b.txt")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("forgotten path must be absent in the new branch, stat err=%v", err)
	}
	kept := filepath.Join(t.TempDir(), "kept")
	if _, se, code := runHyper(t, "unpack", capsule, "main", kept); code != 0 {
		t.Fatalf("unpack main: %d %s", code, se)
	}
	if b, err := os.ReadFile(filepath.Join(kept, "secret", "b.txt")); err != nil || string(b) != "beta" {
		t.Fatalf("parent branch must keep the file: %q %v", b, err)
	}
	if _, se, code := runHyper(t, "verify", capsule); code != 0 {
		t.Fatalf("capsule with whiteout must still verify: %d %s", code, se)
	}
}

func TestDEAD3PrivateCapsuleSealAndWrongKeyRefused(t *testing.T) {
	capsule := dead3Capsule(t)
	keyDir := filepath.Join(t.TempDir(), "heal")
	if _, err := localHealingKey(keyDir); err != nil { // test fixture only: a key the node "already has"
		t.Fatal(err)
	}
	sealed := filepath.Join(t.TempDir(), "p.xyze")
	if so, se, code := runHyper(t, "pack-private", capsule, sealed, "--key-dir", keyDir); code != 0 || !strings.Contains(so, "PACKED PRIVATE") {
		t.Fatalf("pack-private: code=%d out=%s err=%s", code, so, se)
	}
	raw, err := os.ReadFile(sealed)
	if err != nil || !bytes.HasPrefix(raw, []byte("XYZE")) || bytes.Contains(raw, []byte("alpha")) {
		t.Fatalf("sealed file must be XYZE and not leak plaintext: err=%v", err)
	}
	if so, se, code := runHyper(t, "verify-private", sealed, "--key-dir", keyDir); code != 0 || !strings.Contains(so, "VERIFIED PRIVATE") {
		t.Fatalf("verify-private right key: code=%d out=%s err=%s", code, so, se)
	}
	// wrong key must be refused
	other := filepath.Join(t.TempDir(), "other")
	if _, err := localHealingKey(other); err != nil {
		t.Fatal(err)
	}
	if _, se, code := runHyper(t, "verify-private", sealed, "--key-dir", other); code != 1 || !strings.Contains(se, "ERR_XYZE_WRONG_KEY_OR_TAMPERED") {
		t.Fatalf("wrong key must be refused: code=%d stderr=%s", code, se)
	}
	// no key present: refuse, and never create one
	empty := filepath.Join(t.TempDir(), "nokey")
	if _, se, code := runHyper(t, "pack-private", capsule, filepath.Join(t.TempDir(), "q.xyze"), "--key-dir", empty); code != 1 || !strings.Contains(se, "healing.key") {
		t.Fatalf("missing key must be refused: code=%d stderr=%s", code, se)
	}
	if _, err := os.Stat(filepath.Join(empty, "healing.key")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("pack-private must never create a key, stat err=%v", err)
	}
	// refuse to overwrite an existing output
	if _, _, code := runHyper(t, "pack-private", capsule, sealed, "--key-dir", keyDir); code != 1 {
		t.Fatalf("existing output must not be overwritten")
	}
}

func TestDEAD3PackPrivateRefusesExistingStageFile(t *testing.T) {
	capsule := dead3Capsule(t)
	keyDir := filepath.Join(t.TempDir(), "heal")
	if _, err := localHealingKey(keyDir); err != nil { // test fixture only
		t.Fatal(err)
	}
	dst := filepath.Join(t.TempDir(), "out.xyze")
	stage := dst + ".stage"
	if err := os.WriteFile(stage, []byte("PRECIOUS-USER-FILE"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, se, code := runHyper(t, "pack-private", capsule, dst, "--key-dir", keyDir); code != 1 || !strings.Contains(se, "refusing to overwrite") {
		t.Fatalf("existing .stage must be refused: code=%d stderr=%s", code, se)
	}
	if b, err := os.ReadFile(stage); err != nil || string(b) != "PRECIOUS-USER-FILE" {
		t.Fatalf("user's .stage file must stay untouched: %q err=%v", b, err)
	}
	if _, err := os.Lstat(dst); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("no output must be written, stat err=%v", err)
	}
}

func TestDEAD3HelpListsNewCommands(t *testing.T) {
	for _, c := range []string{"pack-private", "verify-private", "branch"} {
		if buildCommandTable()[c] == nil {
			t.Fatalf("command table lacks %q", c)
		}
	}
	so, _, code := runHyper(t, "help")
	if code != 0 || !strings.Contains(so, "pack-private") || !strings.Contains(so, "verify-private") || !strings.Contains(so, "--forget") {
		t.Fatalf("help text must list the new entries, code=%d", code)
	}
}
