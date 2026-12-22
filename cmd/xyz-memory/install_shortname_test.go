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

// 短名 xyz：装好 xyz-memory 后，只有在 xyz 没被占用时才建 xyz -> xyz-memory 链接（rc 扫描只是提示用）；
// 绝不覆盖已有程序，短名这一步绝不改 shell 配置（PATH 的写入另见 install_path_test.go）。每个夹具一个假 HOME，PATH 只放系统目录，
// 免得本机已有的 xyz（例如 ~/bin/xyz）让结果因机器而异。
func TestInstallShortName(t *testing.T) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		t.Skip("install.sh supports macOS and Linux")
	}
	const release = "#!/bin/sh\necho 'xyz-memory v0.0.0-test (github.com/zxx820102-create/xyz-kernel)'\n"
	asset := "xyz-memory-" + runtime.GOOS + "-" + runtime.GOARCH
	write := func(t *testing.T, path, data string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(data), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	read := func(t *testing.T, path string) string {
		t.Helper()
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	newHome := func(t *testing.T) string {
		home := t.TempDir()
		write(t, filepath.Join(home, "fake", "curl"), "#!/bin/sh\nset -eu\nwhile [ \"$1\" != -o ]; do shift; done\ncp \"$HOME/fake/${2##*/}\" \"$2\"\n")
		write(t, filepath.Join(home, "fake", asset), release)
		write(t, filepath.Join(home, "fake", "SHA256SUMS.txt"), fmt.Sprintf("%x  %s\n", sha256.Sum256([]byte(release)), asset))
		return home
	}
	var extraEnv []string // 个别夹具临时加的环境变量（如 XDG_CONFIG_HOME），用完清空
	// 安装器是 POSIX sh（curl … | sh）；有 dash 时另跑一遍，抓 bash 专属写法。
	installIn := func(t *testing.T, shell, home, extraPath string, viaStdin bool, flags ...string) (string, error) {
		t.Helper()
		ctx, cancel := context.WithTimeout(context.Background(), 9*time.Second)
		defer cancel()
		script := filepath.Join("..", "..", "scripts", "install.sh")
		cmd := exec.CommandContext(ctx, shell, append([]string{script}, flags...)...)
		if viaStdin { // curl … | sh：脚本本身占着 stdin，不能提问
			cmd = exec.CommandContext(ctx, shell, append([]string{"-s", "--"}, flags...)...)
			f, err := os.Open(script)
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			cmd.Stdin = f
		}
		cmd.WaitDelay = time.Second
		path := filepath.Join(home, "fake") + ":" + extraPath + "/usr/bin:/bin:/usr/sbin:/sbin"
		cmd.Env = append([]string{"HOME=" + home, "TMPDIR=" + home, "PATH=" + path, "XYZ_VERSION=v0.0.0-test"}, extraEnv...)
		out, err := cmd.CombinedOutput()
		if ctx.Err() != nil {
			t.Fatalf("installer hung: %v, %s", ctx.Err(), out)
		}
		return string(out), err
	}
	install := func(t *testing.T, home, extraPath string, viaStdin bool, flags ...string) (string, error) {
		t.Helper()
		return installIn(t, "sh", home, extraPath, viaStdin, flags...)
	}
	bin := func(home string) string { return filepath.Join(home, ".local", "bin") }
	linkTarget := func(home string) (string, bool) {
		dest, err := os.Readlink(filepath.Join(bin(home), "xyz"))
		return dest, err == nil
	}
	noXYZ := func(t *testing.T, home string) {
		t.Helper()
		if _, err := os.Lstat(filepath.Join(bin(home), "xyz")); !os.IsNotExist(err) {
			t.Fatalf("xyz must not be created: %v", err)
		}
	}

	shells := []string{"sh"}
	if _, err := exec.LookPath("dash"); err == nil {
		shells = append(shells, "dash")
	}
	for _, shell := range shells {
		t.Run(shell+" clean home gets both names via stdin and rerun keeps them", func(t *testing.T) {
			home := newHome(t)
			out, err := installIn(t, shell, home, "", true)
			if dest, ok := linkTarget(home); err != nil || !ok || dest != "xyz-memory" {
				t.Fatalf("want xyz -> xyz-memory: %q %v, %v, %s", dest, ok, err, out)
			}
			if read(t, filepath.Join(bin(home), "xyz")) != release || !strings.Contains(out, "xyz start") ||
				!strings.Contains(out, "\""+filepath.Join(bin(home), "xyz-memory")+"\" start") || !strings.Contains(out, "rm \""+filepath.Join(bin(home), "xyz")+"\"") {
				t.Fatalf("xyz must run the installed program and be the suggested command: %s", out)
			}
			out, err = installIn(t, shell, home, "", false)
			if err != nil || !strings.Contains(out, "Already installed") || !strings.Contains(out, "already points to xyz-memory") {
				t.Fatalf("rerun: %v, %s", err, out)
			}
		})
	}

	t.Run("identical rerun adds the short name an older installer did not", func(t *testing.T) {
		home := newHome(t)
		write(t, filepath.Join(bin(home), "xyz-memory"), release)
		out, err := install(t, home, "", false)
		if dest, ok := linkTarget(home); err != nil || !ok || dest != "xyz-memory" || !strings.Contains(out, "Already installed") {
			t.Fatalf("want xyz -> xyz-memory after identical rerun: %q %v, %v, %s", dest, ok, err, out)
		}
	})
	// 每个夹具一个新 HOME；同一个文件名可以出现多次。最后几条是不在行首的 alias（REVIEW-name-2）。
	rcCases := []struct{ rc, body string }{
		{".zshrc", "alias xyz='bash ~/XYZ/scripts/xyz-start.sh'\n"},
		{".zprofile", "  alias -g xyz=ls\n"},
		{".bashrc", "xyz() { echo hi; }\n"},
		{".bash_profile", "function xyz {\n echo hi\n}\n"},
		{".config/fish/config.fish", "alias xyz 'echo hi'\n"},
		{".config/fish/functions/xyz.fish", "function xyz\nend\n"},
		{".zshenv", "alias 'xyz=echo mine'\n"},
		{".bash_aliases", "alias \"xyz=echo mine\"\n"},
		{".profile", "alias ll=ls xyz=foo\n"},
		{".zshrc", "[ -x /bin/sh ] && alias xyz=foo\n"},
		{".bashrc", "if true; then alias xyz=foo; fi\n"},
		{".zshrc", "export A=1; alias xyz=foo\n"},
		{".zlogin", "alias ll='ls -la' xyz=foo\n"},
		{".bashrc", "if true\nthen alias xyz=\"echo mine\"\nfi\n"},
		// REVIEW-name-r3-1：名字本身带引号、fish 自动加载的 conf.d、反斜杠 alias、zsh-abbr 写法。
		{".zshrc", "alias \"xyz\"=foo\n"},
		{".bashrc", "alias 'xyz'='foo'\n"},
		{".config/fish/conf.d/my.fish", "alias xyz foo\n"},
		{".zshrc", "\\alias xyz=foo\n"},
		{".zshrc", "abbr xyz=\"git status\"\n"},
		// REVIEW-name-r3-2：bash 自己读的 .bash_login、fish 3.0–3.5 存通用缩写的 fish_variables、
		// 带参数选项的 fish abbr、zsh-abbr 存档里名字带引号。
		{".bash_login", "alias xyz=foo\n"},
		{".config/fish/fish_variables", "# This file contains fish universal variable definitions.\n# VERSION: 3.0\nSETUVAR _fish_abbr_xyz:git\\x20status\n"},
		{".config/fish/config.fish", "abbr --add --position anywhere xyz ls\n"},
		{".zshrc", "abbr \"xyz\"=\"git status\"\n"},
	}
	for i, c := range rcCases {
		rc, body := c.rc, c.body
		t.Run(fmt.Sprintf("shell config %s #%d keeps xyz", rc, i), func(t *testing.T) {
			home := newHome(t)
			write(t, filepath.Join(home, rc), body)
			out, err := install(t, home, "", false)
			if err != nil || read(t, filepath.Join(bin(home), "xyz-memory")) != release {
				t.Fatalf("xyz-memory should still install: %v, %s", err, out)
			}
			noXYZ(t, home)
			if !strings.HasPrefix(read(t, filepath.Join(home, rc)), body) || !strings.Contains(out, rc) || !strings.Contains(out, "use xyz-memory") {
				t.Fatalf("rc must be named and left byte-identical: %s", out)
			}
		})
	}

	t.Run("unreadable shell config counts as taken", func(t *testing.T) {
		if os.Geteuid() == 0 {
			t.Skip("root can read any file")
		}
		home := newHome(t)
		rc := filepath.Join(home, ".zshrc")
		write(t, rc, "alias xyz=foo\n")
		if err := os.Chmod(rc, 0); err != nil {
			t.Fatal(err)
		}
		defer os.Chmod(rc, 0o644)
		out, err := install(t, home, "", false)
		if err != nil || !strings.Contains(out, "could not read") {
			t.Fatalf("%v, %s", err, out)
		}
		noXYZ(t, home)
	})

	t.Run("lookalike aliases and comments do not block", func(t *testing.T) {
		home := newHome(t)
		write(t, filepath.Join(home, ".zshrc"), "alias xyz-memory=true\nalias xyzw=true\n# alias xyz=old\nalias 'xyzw=1'\nalias xyz-dash=\"bash x\"\n"+
			"  # alias xyz=old\n# [ -x x ] && alias xyz=foo\n\t# if true; then alias xyz=foo; fi\nunalias xyz\nalias foo=xyz\nmy_xyz() { :; }\n")
		write(t, filepath.Join(home, ".config", "fish", "fish_variables"), "SETUVAR _fish_abbr_xyzz:x\nSETUVAR fish_greeting:xyz\n")
		if out, err := install(t, home, "", false); err != nil {
			t.Fatalf("%v, %s", err, out)
		}
		if dest, ok := linkTarget(home); !ok || dest != "xyz-memory" {
			t.Fatalf("want link, got %q %v", dest, ok)
		}
	})

	t.Run("another xyz on PATH is never shadowed", func(t *testing.T) {
		home := newHome(t)
		other := filepath.Join(home, "otherbin", "xyz")
		write(t, other, "#!/bin/sh\necho other\n")
		out, err := install(t, home, filepath.Dir(other)+":", false)
		noXYZ(t, home)
		if err != nil || !strings.Contains(out, other) || read(t, other) != "#!/bin/sh\necho other\n" {
			t.Fatalf("%v, %s", err, out)
		}
	})

	t.Run("fish config under XDG_CONFIG_HOME keeps xyz", func(t *testing.T) {
		home := newHome(t)
		xdg := filepath.Join(home, "xdg")
		write(t, filepath.Join(xdg, "fish", "conf.d", "a.fish"), "alias xyz foo\n")
		extraEnv = []string{"XDG_CONFIG_HOME=" + xdg}
		defer func() { extraEnv = nil }()
		out, err := install(t, home, "", false)
		noXYZ(t, home)
		if err != nil || !strings.Contains(out, filepath.Join(xdg, "fish", "conf.d", "a.fish")) {
			t.Fatalf("%v, %s", err, out)
		}
	})

	// fish 的 functions/xyz.fish 是悬空链接（dotfiles 盘没挂上）：挂上后 fish 就有 xyz 函数。
	t.Run("dangling fish functions/xyz.fish keeps xyz", func(t *testing.T) {
		home := newHome(t)
		fn := filepath.Join(home, ".config", "fish", "functions", "xyz.fish")
		if err := os.MkdirAll(filepath.Dir(fn), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(filepath.Join(home, "unmounted", "xyz.fish"), fn); err != nil {
			t.Fatal(err)
		}
		out, err := install(t, home, "", false)
		noXYZ(t, home)
		if err != nil || !strings.Contains(out, fn) {
			t.Fatalf("%v, %s", err, out)
		}
	})

	// 别的 PATH 目录里指向不存在之处的 xyz（外接盘没挂上）：command -v 看不到，盘一挂上就抢先。
	t.Run("dangling xyz link elsewhere on PATH keeps xyz", func(t *testing.T) {
		home := newHome(t)
		dir := filepath.Join(home, "extbin")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(filepath.Join(home, "unmounted", "xyz"), filepath.Join(dir, "xyz")); err != nil {
			t.Fatal(err)
		}
		out, err := install(t, home, dir+":", false)
		noXYZ(t, home)
		if err != nil || !strings.Contains(out, filepath.Join(dir, "xyz")) || !strings.Contains(out, "points nowhere") {
			t.Fatalf("%v, %s", err, out)
		}
	})

	t.Run("existing file or dangling link named xyz is untouched even with --force", func(t *testing.T) {
		home := newHome(t)
		write(t, filepath.Join(bin(home), "xyz"), "#!/bin/sh\necho mine\n")
		if out, err := install(t, home, "", false, "--force"); err != nil || read(t, filepath.Join(bin(home), "xyz")) != "#!/bin/sh\necho mine\n" {
			t.Fatalf("regular xyz replaced: %v, %s", err, out)
		}
		home = newHome(t)
		if err := os.MkdirAll(bin(home), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink("nowhere", filepath.Join(bin(home), "xyz")); err != nil {
			t.Fatal(err)
		}
		out, err := install(t, home, "", false, "--force")
		if dest, _ := linkTarget(home); err != nil || dest != "nowhere" {
			t.Fatalf("dangling xyz replaced: %q %v, %s", dest, err, out)
		}
	})

	// Existing user machine: .zshrc has alias xyz, and ~/.local/bin/xyz-memory is an unrecognized binary -> leave untouched.
	t.Run("owner machine fixture changes nothing", func(t *testing.T) {
		home := newHome(t)
		const zshrc = "alias xyz='bash ~/XYZ/scripts/xyz-start.sh'\n"
		const daily = "#!/bin/sh\necho 'xyz 12.27.0'\n"
		write(t, filepath.Join(home, ".zshrc"), zshrc)
		write(t, filepath.Join(bin(home), "xyz-memory"), daily)
		out, err := install(t, home, "", true)
		if err == nil || read(t, filepath.Join(bin(home), "xyz-memory")) != daily || read(t, filepath.Join(home, ".zshrc")) != zshrc {
			t.Fatalf("must refuse and leave everything: %v, %s", err, out)
		}
		noXYZ(t, home)
	})
}
