package main

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// PIT-S1221-01 边角：换了位置的 rc、不同 shell、写不得的 rc、悬空链接、危险目录名。
func TestInstallWritesPathEdges(t *testing.T) {
	t.Run("ZDOTDIR moves the zsh rc", func(t *testing.T) {
		e := pthNew(t, "/bin/zsh")
		zd := filepath.Join(e.home, "zdot")
		e.env = append(e.env, "ZDOTDIR="+zd)
		e.install(t)
		if !strings.Contains(pthRead(t, filepath.Join(zd, ".zshrc")), pthLine) {
			t.Fatal("line must go to $ZDOTDIR/.zshrc")
		}
		if _, err := os.Lstat(filepath.Join(e.home, ".zshrc")); !os.IsNotExist(err) {
			t.Fatalf("~/.zshrc must stay untouched: %v", err)
		}
	})
	t.Run("bash picks the file its login or interactive shell reads", func(t *testing.T) {
		e := pthNew(t, "/bin/bash")
		want := ".bashrc" // Linux 交互终端读 .bashrc；macOS 的终端是登录 shell，不读 .bashrc
		if runtime.GOOS == "darwin" {
			want = ".bash_login" // 已有 .bash_login 时不能新建 .bash_profile 把它顶掉（E12）
			pthWrite(t, filepath.Join(e.home, ".bash_login"), "# mine\n")
		}
		e.install(t)
		if !strings.Contains(pthRead(t, filepath.Join(e.home, want)), pthLine) {
			t.Fatalf("line must go to ~/%s", want)
		}
		if _, err := os.Lstat(filepath.Join(e.home, ".bash_profile")); runtime.GOOS == "darwin" && !os.IsNotExist(err) {
			t.Fatalf("must not create .bash_profile next to .bash_login: %v", err)
		}
	})
	t.Run("fish gets its own conf.d file and no user file is edited", func(t *testing.T) {
		e := pthNew(t, "/usr/bin/fish")
		e.env = append(e.env, "XDG_CONFIG_HOME="+filepath.Join(e.home, "xdg"))
		out := e.install(t)
		f := filepath.Join(e.home, "xdg", "fish", "conf.d", "xyz-memory-path.fish")
		if got := pthRead(t, f); !strings.Contains(got, "$HOME/.local/bin") || !strings.Contains(out, f) {
			t.Fatalf("fish file %q, output:\n%s", got, out)
		}
	})
	t.Run("install dir with a quote is never written into an rc", func(t *testing.T) {
		e := pthNew(t, "/bin/zsh")
		e.env = append(e.env, "XYZ_INSTALL_DIR="+filepath.Join(e.home, "a\"b"))
		e.install(t)
		if _, err := os.Lstat(filepath.Join(e.home, ".zshrc")); !os.IsNotExist(err) {
			t.Fatalf("rc written for an unsafe directory name: %v", err)
		}
	})
	t.Run("the PATH lines are not read as an alias: short name still gets made later", func(t *testing.T) {
		e := pthNew(t, "/bin/zsh", "XYZ_NO_SHORT_NAME=1")
		e.install(t)
		e.env = append(e.env, "XYZ_NO_SHORT_NAME=")
		e.install(t)
		if dest, err := os.Readlink(filepath.Join(e.bin(), "xyz")); err != nil || dest != "xyz-memory" {
			t.Fatalf("xyz link missing: %q %v", dest, err)
		}
	})
	t.Run("the output says which lines were added", func(t *testing.T) {
		e := pthNew(t, "/bin/zsh")
		pthWrite(t, filepath.Join(e.home, ".zshrc"), "export FOO=1\nalias ll='ls -l'") // 没有结尾换行：补一个换行后，新增的是第 3、4 行
		if out := e.install(t); !strings.Contains(out, "第 3–4 行") {
			t.Fatalf("must name the added lines:\n%s", out)
		}
		e = pthNew(t, "/bin/zsh")
		if out := e.install(t); !strings.Contains(out, "第 1–2 行") {
			t.Fatalf("a new file gets lines 1-2:\n%s", out)
		}
	})
	t.Run("opt-out under fish prints fish syntax, not an export line", func(t *testing.T) {
		e := pthNew(t, "/usr/bin/fish", "XYZ_NO_MODIFY_PATH=1")
		out := e.install(t)
		if !strings.Contains(out, "fish_add_path") || strings.Contains(out, "export PATH=") {
			t.Fatalf("fish users need a fish command:\n%s", out)
		}
	})
	// 复核 N6：tcsh/csh 不读 ~/.profile，写进去再说「新开窗口直接打」就是说假话；改为只打印它们认的写法。
	for _, sh := range []string{"/bin/tcsh", "/bin/csh"} {
		t.Run(sh+" is never promised a working PATH from ~/.profile", func(t *testing.T) {
			e := pthNew(t, sh)
			out := e.install(t)
			if _, err := os.Lstat(filepath.Join(e.home, ".profile")); !os.IsNotExist(err) {
				t.Fatalf("~/.profile written for a shell that does not read it: %v", err)
			}
			if !strings.Contains(out, "set path = (") || strings.Contains(out, "export PATH=") || strings.Contains(out, "已把 PATH 写进") {
				t.Fatalf("csh users need a csh command and no false promise:\n%s", out)
			}
		})
	}
	// 复核 T2（E39）：tcsh 启动时有 ~/.tcshrc 就只读它、不读 ~/.cshrc；打印的命令必须指向它读的那个文件。
	// macOS 的 /bin/csh 就是 tcsh，同样要跟着走；Linux 上的 csh 不一定读 .tcshrc，所以只在 macOS 测 csh。
	shells := []string{"/bin/tcsh"}
	if runtime.GOOS == "darwin" {
		shells = append(shells, "/bin/csh")
	}
	for _, sh := range shells {
		t.Run(sh+" with an existing ~/.tcshrc is pointed at that file, not .cshrc", func(t *testing.T) {
			e := pthNew(t, sh)
			pthWrite(t, filepath.Join(e.home, ".tcshrc"), "# mine\n")
			out := e.install(t)
			if !strings.Contains(out, ">> "+filepath.Join(e.home, ".tcshrc")) || strings.Contains(out, ".cshrc") {
				t.Fatalf("tcsh reads ~/.tcshrc first; the printed command must append there:\n%s", out)
			}
			if got := pthRead(t, filepath.Join(e.home, ".tcshrc")); got != "# mine\n" {
				t.Fatalf("installer must only print for csh, not edit: %q", got)
			}
		})
	}
}
