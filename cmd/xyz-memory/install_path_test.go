package main

import (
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

// PIT-S1221-01：装完新开终端就 command not found。安装器在安装目录不在 PATH 时，
// 按用户的 shell 往对应配置文件末尾追加带标记的两行（先备份、不重复、可关、说清怎么撤回）。
// 每个夹具一个假 HOME，绝不碰真实的 rc 文件。
type pthEnv struct {
	home string
	env  []string
}

func pthNew(t *testing.T, shell string, extra ...string) *pthEnv {
	t.Helper()
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		t.Skip("install.sh supports macOS and Linux")
	}
	home := t.TempDir()
	const release = "#!/bin/sh\necho 'xyz-memory v0.0.0-test (github.com/zxx820102-create/xyz-kernel)'\n"
	asset := "xyz-memory-" + runtime.GOOS + "-" + runtime.GOARCH
	pthWrite(t, filepath.Join(home, "fake", "curl"), "#!/bin/sh\nset -eu\nwhile [ \"$1\" != -o ]; do shift; done\ncp \"$HOME/fake/${2##*/}\" \"$2\"\n")
	pthWrite(t, filepath.Join(home, "fake", asset), release)
	pthWrite(t, filepath.Join(home, "fake", "SHA256SUMS.txt"), fmt.Sprintf("%x  %s\n", sha256.Sum256([]byte(release)), asset))
	env := []string{"HOME=" + home, "TMPDIR=" + home, "XYZ_VERSION=v0.0.0-test", "PATH=" + filepath.Join(home, "fake") + ":/usr/bin:/bin:/usr/sbin:/sbin"}
	if shell != "" {
		env = append(env, "SHELL="+shell)
	}
	return &pthEnv{home: home, env: append(env, extra...)}
}

func pthWrite(t *testing.T, path, data string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(data), 0o755); err != nil {
		t.Fatal(err)
	}
}

func pthRead(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func (e *pthEnv) install(t *testing.T) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "sh", filepath.Join("..", "..", "scripts", "install.sh"))
	cmd.Env = e.env
	cmd.WaitDelay = time.Second
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("install failed: %v\n%s", err, out)
	}
	return string(out)
}

func (e *pthEnv) bin() string { return filepath.Join(e.home, ".local", "bin") }

// 在干净环境里 source 这个 rc，看 xyz-memory 是不是真的找得到。
func (e *pthEnv) sourceFinds(t *testing.T, rc string) {
	t.Helper()
	cmd := exec.Command("env", "-i", "HOME="+e.home, "PATH=/usr/bin:/bin", "sh", "-c", ". \""+rc+"\"; command -v xyz-memory")
	out, err := cmd.CombinedOutput()
	if want := filepath.Join(e.bin(), "xyz-memory"); err != nil || strings.TrimSpace(string(out)) != want {
		t.Fatalf("sourcing %s must put xyz-memory on PATH: %q, %v (want %s)", rc, out, err, want)
	}
}

func pthBackups(t *testing.T, rc string) []string {
	t.Helper()
	m, err := filepath.Glob(rc + ".xyz-bak-*")
	if err != nil {
		t.Fatal(err)
	}
	return m
}

const pthLine = "export PATH=\"$HOME/.local/bin:$PATH\""

func TestInstallWritesPath(t *testing.T) {
	t.Run("zsh: appends marked lines, backs up, keeps original bytes, finds the binary", func(t *testing.T) {
		e := pthNew(t, "/bin/zsh")
		rc := filepath.Join(e.home, ".zshrc")
		const orig = "export FOO=1\nalias ll='ls -l'" // 没有结尾换行：标记不能粘在这行后面
		pthWrite(t, rc, orig)
		out := e.install(t)
		got := pthRead(t, rc)
		if !strings.HasPrefix(got, orig+"\n") || strings.Count(got, pthLine) != 1 || !strings.Contains(got, "# added by xyz-memory install.sh") {
			t.Fatalf("rc after install: %q", got)
		}
		baks := pthBackups(t, rc)
		if len(baks) != 1 || pthRead(t, baks[0]) != orig {
			t.Fatalf("want one backup holding the original bytes: %v", baks)
		}
		for _, want := range []string{rc, baks[0], "撤回", "Undo", "XYZ_NO_MODIFY_PATH=1", "\"" + filepath.Join(e.bin(), "xyz-memory") + "\" start"} {
			if !strings.Contains(out, want) {
				t.Errorf("output must mention %q:\n%s", want, out)
			}
		}
		e.sourceFinds(t, rc)
	})
	t.Run("rerun does not add a second copy or a second backup", func(t *testing.T) {
		e := pthNew(t, "/bin/zsh")
		rc := filepath.Join(e.home, ".zshrc")
		pthWrite(t, rc, "export FOO=1\n")
		e.install(t)
		first := pthRead(t, rc)
		out := e.install(t)
		if pthRead(t, rc) != first || len(pthBackups(t, rc)) != 1 || !strings.Contains(out, rc) {
			t.Fatalf("rerun changed things: %q baks=%v\n%s", pthRead(t, rc), pthBackups(t, rc), out)
		}
	})
	t.Run("a hand-written identical line counts as already there", func(t *testing.T) {
		e := pthNew(t, "/bin/zsh")
		rc := filepath.Join(e.home, ".zshrc")
		pthWrite(t, rc, pthLine+"\n")
		e.install(t)
		if got := pthRead(t, rc); got != pthLine+"\n" {
			t.Fatalf("must not duplicate the user's own line: %q", got)
		}
	})
	t.Run("XYZ_NO_MODIFY_PATH=1 leaves every rc alone and prints the command", func(t *testing.T) {
		e := pthNew(t, "/bin/zsh", "XYZ_NO_MODIFY_PATH=1")
		out := e.install(t)
		if _, err := os.Lstat(filepath.Join(e.home, ".zshrc")); !os.IsNotExist(err) || !strings.Contains(out, "export PATH=") {
			t.Fatalf("opt-out ignored (%v):\n%s", err, out)
		}
	})
	t.Run("install dir already on PATH: nothing written", func(t *testing.T) {
		e := pthNew(t, "/bin/zsh")
		e.env = append(e.env, "PATH="+filepath.Join(e.home, ".local", "bin")+":"+filepath.Join(e.home, "fake")+":/usr/bin:/bin")
		e.install(t)
		if _, err := os.Lstat(filepath.Join(e.home, ".zshrc")); !os.IsNotExist(err) {
			t.Fatalf("rc touched although PATH already has the directory: %v", err)
		}
	})
	t.Run("unknown shell falls back to .profile", func(t *testing.T) {
		e := pthNew(t, "/usr/bin/ksh") // tcsh/csh 另有处理（N6），ksh 读 .profile；不能留空：macOS 的 /bin/sh 是 bash，会自己补上 SHELL
		e.install(t)
		rc := filepath.Join(e.home, ".profile")
		if !strings.Contains(pthRead(t, rc), pthLine) {
			t.Fatal("line must go to ~/.profile")
		}
		e.sourceFinds(t, rc)
	})
	t.Run("an unwritable rc is left alone and the install still succeeds", func(t *testing.T) {
		e := pthNew(t, "/bin/zsh")
		rc := filepath.Join(e.home, ".zshrc")
		pthWrite(t, rc, "export FOO=1\n")
		if err := os.Chmod(rc, 0o444); err != nil {
			t.Fatal(err)
		}
		out := e.install(t)
		if pthRead(t, rc) != "export FOO=1\n" || !strings.Contains(out, "export PATH=") {
			t.Fatalf("must fall back to printing the command:\n%s", out)
		}
	})
	t.Run("a dangling rc link is not written through", func(t *testing.T) {
		e := pthNew(t, "/bin/zsh")
		rc := filepath.Join(e.home, ".zshrc")
		if err := os.Symlink(filepath.Join(e.home, "gone", "zshrc"), rc); err != nil {
			t.Fatal(err)
		}
		e.install(t)
		if _, err := os.Stat(filepath.Join(e.home, "gone")); !os.IsNotExist(err) {
			t.Fatalf("installer created the link target: %v", err)
		}
	})
	t.Run("a space in the install dir stays quoted", func(t *testing.T) {
		e := pthNew(t, "/bin/zsh")
		e.env = append(e.env, "XYZ_INSTALL_DIR="+filepath.Join(e.home, "my bin"))
		e.install(t)
		if !strings.Contains(pthRead(t, filepath.Join(e.home, ".zshrc")), "export PATH=\"$HOME/my bin:$PATH\"") {
			t.Fatal("space directory must be double-quoted and HOME-relative")
		}
	})
}
