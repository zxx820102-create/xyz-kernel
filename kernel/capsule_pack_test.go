package kernel

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func packGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-c", "user.name=Pack Test", "-c", "user.email=pack@example.invalid"}, args...)...)
	cmd.Dir = dir
	for _, v := range cmd.Environ() {
		if !strings.HasPrefix(v, "GIT_") {
			cmd.Env = append(cmd.Env, v)
		}
	}
	cmd.Env = append(cmd.Env, "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL="+os.DevNull)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func packFixture(t *testing.T, dir, path, data string) {
	t.Helper()
	name := filepath.Join(dir, path)
	if err := os.MkdirAll(filepath.Dir(name), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(name, []byte(data), 0644); err != nil {
		t.Fatal(err)
	}
}

func readPacked(t *testing.T, dir string) PortableCapsule {
	t.Helper()
	out := filepath.Join(t.TempDir(), "test.xyz")
	if _, err := PackDirectoryToCapsule(dir, out, "main", "test"); err != nil {
		t.Fatal(err)
	}
	c, _, _, err := ImportAndVerifyCapsule(out)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestPackGitWorktrees(t *testing.T) {
	root := t.TempDir()
	repo := filepath.Join(root, "repo")
	linked := filepath.Join(root, "linked")
	packGit(t, root, "init", "-q", repo)
	const keep = "docs/星 光.txt"
	packFixture(t, repo, keep, "original")
	packFixture(t, repo, ".gitignore", "*.local")
	for _, path := range []string{"bin/tool", "docs/bin/tool", "hooks/pre-commit", ".git-hooks/xyz-gate",
		".githooks/pre-commit", "custom/xyz-gate", "old.xyz", "old.xyzc"} {
		packFixture(t, repo, path, "excluded")
	}
	packGit(t, repo, "add", "-f", ".")
	packGit(t, repo, "commit", "-qm", "fixture")
	packGit(t, repo, "worktree", "add", "-q", "--detach", linked, "HEAD")
	packFixture(t, repo, ".git/hooks/xyz-gate", "hook binary")
	packGit(t, repo, "config", "core.hooksPath", "custom")
	for _, dir := range []string{repo, linked} {
		t.Run(filepath.Base(dir), func(t *testing.T) {
			info, err := os.Lstat(filepath.Join(dir, ".git"))
			if err != nil || info.IsDir() != (dir == repo) {
				t.Fatalf("unexpected .git fixture: %v, %v", info, err)
			}
			want := filepath.Base(dir)
			packFixture(t, dir, keep, want)
			packGit(t, dir, "add", keep)
			packFixture(t, dir, keep, "unstaged")
			packFixture(t, dir, "untracked", "untracked")
			packFixture(t, dir, "ignored.local", "ignored")
			c := readPacked(t, dir)
			files := c.Branches[0].Overlay
			for path := range files {
				if strings.Contains("/"+strings.ToLower(path)+"/", "/.git/") {
					t.Errorf("Git metadata in capsule: %q", path)
				} else if path != keep && path != ".gitignore" {
					t.Errorf("unexpected path: %q", path)
				}
			}
			if len(files) != 2 || len(c.Blobs) != 2 || string(c.Blobs[files[keep]]) != want || string(c.Blobs[files[".gitignore"]]) != "*.local" {
				t.Errorf("want exactly two indexed files, got %d paths and %d blobs", len(files), len(c.Blobs))
			}
		})
	}
}

func TestPackRelativeSymlink(t *testing.T) {
	root := t.TempDir()
	repo := filepath.Join(root, "repo")
	packGit(t, root, "init", "-q", repo)
	const marker = "outside fixture bytes"
	packFixture(t, root, "outside", marker)
	packFixture(t, repo, "docs/ok", "inside")
	link := filepath.Join(repo, "docs/link")
	if err := os.Symlink(filepath.Join("..", "..", "outside"), link); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	packGit(t, repo, "-c", "core.symlinks=true", "add", ".")
	if err := os.Rename(filepath.Join(repo, "docs/ok"), filepath.Join(repo, "saved")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join("..", "..", "outside"), filepath.Join(repo, "docs/ok")); err != nil {
		t.Fatal(err)
	}
	c := readPacked(t, filepath.Join(repo, "docs"))
	files := c.Branches[0].Overlay
	if len(files) != 1 || string(c.Blobs[files["ok"]]) != "inside" {
		t.Errorf("expected only docs-relative ok, got %v", files)
	}
	for _, blob := range c.Blobs {
		if bytes.Contains(blob, []byte(marker)) {
			t.Error("outside bytes in capsule")
		}
	}
}

func TestPackRequiresGit(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("GIT_CEILING_DIRECTORIES", filepath.Dir(dir))
	packFixture(t, dir, "file", "untracked")
	_, err := PackDirectoryToCapsule(dir, filepath.Join(dir, "out.xyz"), "main", "test")
	if err == nil || !strings.HasPrefix(err.Error(), "pack requires a Git worktree:") {
		t.Fatalf("expected a missing worktree error, got %v", err)
	}
}

func TestPackRejectsUntrackedSubdir(t *testing.T) {
	repo := t.TempDir()
	packGit(t, repo, "init", "-q")
	packFixture(t, repo, "tracked", "outside srcDir")
	packGit(t, repo, "add", "tracked")
	dir := filepath.Join(repo, "src")
	packFixture(t, dir, "file", "untracked")
	out := filepath.Join(repo, "out.xyz")
	_, err := PackDirectoryToCapsule(dir, out, "main", "test")
	if err == nil || err.Error() != "srcDir 下没有被跟踪的文件" {
		t.Errorf("expected no tracked files error, got %v", err)
	}
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Errorf("expected no capsule on disk, stat returned %v", err)
	}
}

// Git normally refuses to index .git, so exercise this separate guard directly.
func TestPackExcludedPaths(t *testing.T) {
	for _, path := range []string{".git", ".git/HEAD", "a/.GiT/config", "nested/.git", "sub/BIN/tool", "tools/custom/hook"} {
		if !excludedPackPath(path, "tools/custom") {
			t.Errorf("allowed %q", path)
		}
	}
	for _, path := range []string{".gitignore", ".github/workflows/ci.yml", "tools/customary/file", "binary/tool"} {
		if excludedPackPath(path, "tools/custom") {
			t.Errorf("excluded %q", path)
		}
	}
}

// 自 capsule_wire_sync.go 挪来（DEAD3：只给测试用的帮手，产品入口没有对应动作）
// PackDirectoryToCapsule snapshots tracked regular files from the Git index under srcDir.
// Unstaged changes, symlinks, VCS metadata (.git/.hg/.svn), hooks, bin and prior capsules are excluded.
func PackDirectoryToCapsule(srcDir, outPath, branchName, author string) (PortableCapsule, error) {
	capObj, _, err := PackDirectoryToCapsuleReport(srcDir, outPath, branchName, author)
	return capObj, err
}
