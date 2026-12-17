package kernel

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// TT-06: pack/unpack must stay inside their directories. Symlinks are made at
// run time (none are committed); fixture bytes live in testdata/capsule_fs/.

func fsFixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", "capsule_fs", name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func fsSymlink(t *testing.T, target, link string) {
	t.Helper()
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("symlinks unavailable on this host: %v", err)
	}
}

// fsCapsule builds a one-branch capsule holding files (rel path -> bytes).
func fsCapsule(t *testing.T, files map[string][]byte) string {
	t.Helper()
	store := NewContentBlobStore()
	base := NewBaseCoWLayer("main", store)
	for p, b := range files {
		base.Write(p, b)
	}
	out := filepath.Join(t.TempDir(), "c.xyz")
	if _, err := ExportCoWToCapsule(out, []*CoWLayer{base}, store); err != nil {
		t.Fatal(err)
	}
	return out
}

// Pack: no VCS metadata of any kind, nothing reached through a symlink.
func TestPackCapsuleFSExcludesVCSAndSymlinks(t *testing.T) {
	root := t.TempDir()
	repo := filepath.Join(root, "repo")
	packGit(t, root, "init", "-q", repo)
	keyBytes, token := fsFixture(t, "pack/outside-id_ed25519"), fsFixture(t, "pack/dot-git-config.txt")
	packFixture(t, repo, "README.md", string(fsFixture(t, "pack/README.md")))
	packFixture(t, repo, "notes.txt", string(fsFixture(t, "pack/notes.txt")))
	packFixture(t, repo, ".hg/hgrc", string(fsFixture(t, "pack/vcs-entry.txt")))
	packFixture(t, repo, ".svn/entries", string(fsFixture(t, "pack/vcs-entry.txt")))
	packFixture(t, repo, "sub/.svn/entries", string(fsFixture(t, "pack/vcs-entry.txt")))
	packFixture(t, root, "outside/id_ed25519", string(keyBytes))
	packGit(t, repo, "add", "-f", ".")
	// a CI token left in .git/config, as actions/checkout does by default
	cfg, err := os.OpenFile(filepath.Join(repo, ".git", "config"), os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	cfg.Write(token)
	cfg.Close()
	// an untracked link to a key outside the tree
	fsSymlink(t, filepath.Join("..", "outside", "id_ed25519"), filepath.Join(repo, "key-link"))
	fsSymlink(t, filepath.Join("..", "outside"), filepath.Join(repo, "dir-link"))

	c := readPacked(t, repo)
	for path := range c.Branches[0].Overlay {
		for _, seg := range strings.Split(strings.ToLower(path), "/") {
			if seg == ".git" || seg == ".hg" || seg == ".svn" {
				t.Errorf("VCS metadata in capsule: %q", path)
			}
		}
	}
	if len(c.Branches[0].Overlay) != 2 {
		t.Errorf("want README.md and notes.txt only, got %v", c.Branches[0].Overlay)
	}
	for _, blob := range c.Blobs {
		if bytes.Contains(blob, []byte("FAKE-OUTSIDE-KEY-0001")) || bytes.Contains(blob, []byte("FAKE-CI-TOKEN-0002")) || bytes.Contains(blob, fsFixture(t, "pack/vcs-entry.txt")) {
			t.Errorf("secret or VCS bytes inside capsule blob")
		}
	}
}

// Unpack: dest/README.md is a link to a file outside dest. Refuse; victim untouched.
func TestUnpackRefusesSymlinkedFile(t *testing.T) {
	root := t.TempDir()
	victim := filepath.Join(root, "victim", "important.txt")
	orig := fsFixture(t, "unpack/victim-important.txt")
	if err := os.MkdirAll(filepath.Dir(victim), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(victim, orig, 0o600); err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(root, "dest")
	if err := os.MkdirAll(dest, 0o700); err != nil {
		t.Fatal(err)
	}
	fsSymlink(t, victim, filepath.Join(dest, "README.md"))
	in := fsCapsule(t, map[string][]byte{"README.md": fsFixture(t, "unpack/README.md")})
	_, err := UnpackCapsuleBranch(in, "main", dest)
	if !errors.Is(err, ErrUnpackSymlink) {
		t.Fatalf("want ErrUnpackSymlink, got %v", err)
	}
	if got, _ := os.ReadFile(victim); !bytes.Equal(got, orig) {
		t.Fatalf("victim outside dest was rewritten: %q", got)
	}
}

// Unpack: an intermediate directory in dest is a link out of dest. Dangling links too.
func TestUnpackRefusesSymlinkedDirAndDangling(t *testing.T) {
	root := t.TempDir()
	outside := filepath.Join(root, "outside")
	if err := os.MkdirAll(outside, 0o700); err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(root, "dest")
	if err := os.MkdirAll(dest, 0o700); err != nil {
		t.Fatal(err)
	}
	fsSymlink(t, outside, filepath.Join(dest, "sub"))
	fsSymlink(t, filepath.Join(outside, "created-by-attack"), filepath.Join(dest, "dangling.txt"))
	for _, rel := range []string{"sub/x.txt", "dangling.txt"} {
		in := fsCapsule(t, map[string][]byte{rel: []byte("payload")})
		if _, err := UnpackCapsuleBranch(in, "main", dest); !errors.Is(err, ErrUnpackSymlink) {
			t.Errorf("%s: want ErrUnpackSymlink, got %v", rel, err)
		}
	}
	if ents, _ := os.ReadDir(outside); len(ents) != 0 {
		t.Errorf("files appeared outside dest: %v", ents)
	}
}

// Unpacked private content must be owner-only (files 0600, dirs 0700).
func TestUnpackModesOwnerOnly(t *testing.T) {
	in := fsCapsule(t, map[string][]byte{"private.txt": fsFixture(t, "unpack/private.txt"), "a/b/deep.txt": []byte("deep")})
	dest := filepath.Join(t.TempDir(), "out")
	if n, err := UnpackCapsuleBranch(in, "main", dest); err != nil || n != 2 {
		t.Fatalf("unpack: n=%d err=%v", n, err)
	}
	if runtime.GOOS == "windows" {
		t.Skip("Windows has no POSIX mode bits (ACLs instead); the 0600/0700 assertion is skipped there")
	}
	for _, rel := range []string{"private.txt", "a/b/deep.txt", "a", "a/b", "."} {
		info, err := os.Lstat(filepath.Join(dest, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatal(err)
		}
		want := os.FileMode(0o600)
		if info.IsDir() {
			want = 0o700
		}
		if got := info.Mode().Perm(); got != want {
			t.Errorf("%s: mode %o, want %o", rel, got, want)
		}
	}
}

// Export temp file is created owner-only; the finished capsule keeps that mode.
func TestExportCapsuleOwnerOnly(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows has no POSIX mode bits; assertion skipped")
	}
	out := fsCapsule(t, map[string][]byte{"a": []byte("a")})
	info, err := os.Stat(out)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm()&0o077 != 0 {
		t.Errorf("exported capsule mode %o is readable by group/other", info.Mode().Perm())
	}
}

// Default unpack never replaces an existing file; --overwrite replaces it but never follows a link.
func TestUnpackExistingFileNeedsOverwrite(t *testing.T) {
	// TESTGAP: Pass 1 must refuse BEFORE anything is written. The files are visited in Go's
	// random map order, so with only a couple of files a "refuse while writing" implementation
	// (no read-only first pass) is red only about half the time. With one clash among many
	// files in separate directories it writes something before the clash with probability
	// 1 - 1/(spread+1) per round; rounds fresh destinations make a green run astronomically
	// unlikely (about (1/41)^8).
	const spread, rounds = 40, 8
	files := map[string][]byte{"README.md": []byte("new")}
	for i := 0; i < spread; i++ {
		files[fmt.Sprintf("d%02d/other.txt", i)] = []byte("o")
	}
	in := fsCapsule(t, files)
	for round := 0; round < rounds; round++ {
		d := filepath.Join(t.TempDir(), "out")
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(d, "README.md"), []byte("mine"), 0o644); err != nil {
			t.Fatal(err)
		}
		n, err := UnpackCapsuleBranch(in, "main", d)
		if !errors.Is(err, ErrUnpackExists) || n != 0 {
			t.Fatalf("round %d: want ErrUnpackExists and nothing written, got n=%d err=%v", round, n, err)
		}
		entries, err := os.ReadDir(d)
		if err != nil {
			t.Fatal(err)
		}
		if len(entries) != 1 || entries[0].Name() != "README.md" {
			t.Fatalf("round %d: partial unpack, dest holds %d entries (want only README.md)", round, len(entries))
		}
		if got, _ := os.ReadFile(filepath.Join(d, "README.md")); string(got) != "mine" {
			t.Fatalf("round %d: existing file changed: %q", round, got)
		}
	}
	dest := filepath.Join(t.TempDir(), "out")
	if err := os.MkdirAll(dest, 0o700); err != nil {
		t.Fatal(err)
	}
	mine := filepath.Join(dest, "README.md")
	if err := os.WriteFile(mine, []byte("mine"), 0o644); err != nil {
		t.Fatal(err)
	}
	if n, err := UnpackCapsuleBranchOpts(in, "main", dest, true); err != nil || n != len(files) {
		t.Fatalf("overwrite: n=%d err=%v (want %d)", n, err, len(files))
	}
	if got, _ := os.ReadFile(mine); string(got) != "new" {
		t.Fatalf("overwrite did not replace: %q", got)
	}
	if runtime.GOOS != "windows" {
		if info, _ := os.Stat(mine); info.Mode().Perm() != 0o600 {
			t.Errorf("overwritten file mode %o, want 600", info.Mode().Perm())
		}
	}
}

func TestUnpackOverwriteStillRefusesSymlink(t *testing.T) {
	root := t.TempDir()
	victim := filepath.Join(root, "victim.txt")
	if err := os.WriteFile(victim, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(root, "dest")
	if err := os.MkdirAll(dest, 0o700); err != nil {
		t.Fatal(err)
	}
	fsSymlink(t, victim, filepath.Join(dest, "README.md"))
	in := fsCapsule(t, map[string][]byte{"README.md": []byte("x")})
	if _, err := UnpackCapsuleBranchOpts(in, "main", dest, true); !errors.Is(err, ErrUnpackSymlink) {
		t.Fatalf("want ErrUnpackSymlink, got %v", err)
	}
	if got, _ := os.ReadFile(victim); string(got) != "keep" {
		t.Fatalf("victim changed: %q", got)
	}
}

// dest itself may sit below a link (macOS /var, /tmp); only paths below dest are checked.
func TestUnpackDestBehindLinkOK(t *testing.T) {
	root := t.TempDir()
	real := filepath.Join(root, "real")
	if err := os.MkdirAll(real, 0o700); err != nil {
		t.Fatal(err)
	}
	fsSymlink(t, real, filepath.Join(root, "alias"))
	in := fsCapsule(t, map[string][]byte{"a/b.txt": []byte("b")})
	if n, err := UnpackCapsuleBranch(in, "main", filepath.Join(root, "alias", "d")); err != nil || n != 1 {
		t.Fatalf("n=%d err=%v", n, err)
	}
}

func TestPackReportListsSkippedSymlinks(t *testing.T) {
	root := t.TempDir()
	repo := filepath.Join(root, "repo")
	packGit(t, root, "init", "-q", repo)
	packFixture(t, repo, "ok.txt", "ok")
	fsSymlink(t, "ok.txt", filepath.Join(repo, "link.txt"))
	packGit(t, repo, "-c", "core.symlinks=true", "add", ".")
	_, skipped, err := PackDirectoryToCapsuleReport(repo, filepath.Join(root, "o.xyz"), "main", "t")
	if err != nil || len(skipped) != 1 || skipped[0] != "link.txt (symlink)" {
		t.Fatalf("skipped=%v err=%v", skipped, err)
	}
}
