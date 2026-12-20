package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// 一个程序两个名字：按 argv[0] 认 xyz 或 xyz-memory，功能一样，只换提示里的名字。
func TestProgramNameFromArgv0(t *testing.T) {
	for argv0, want := range map[string]string{
		"xyz":                          "xyz",
		"/usr/local/bin/xyz":           "xyz",
		"XYZ":                          "xyz", // macOS 默认不分大小写，打 XYZ 也会跑到这里
		"Xyz.EXE":                      "xyz",
		`C:\bin\xyz.exe`:               "xyz",
		"xyz-memory":                   "xyz-memory",
		"/opt/a/.local/bin/xyz-memory": "xyz-memory",
		"xyz-memory.exe":               "xyz-memory",
		"xyz-memory.test":              "xyz-memory",
		"xyz-memory-darwin-arm64":      "xyz-memory",
		"xyzw":                         "xyz-memory",
		"":                             "xyz-memory",
	} {
		if got := programName(argv0); got != want {
			t.Errorf("programName(%q) = %q, want %q", argv0, got, want)
		}
	}
}

func withProgName(t *testing.T, name string) {
	t.Helper()
	old := progName
	progName = name
	t.Cleanup(func() { progName = old })
}

func TestShortNameHelpAndUsage(t *testing.T) {
	for _, name := range []string{"xyz", "xyz-memory"} {
		withProgName(t, name)
		full, err := runOut(t, "help")
		if err != nil || !strings.HasPrefix(full, "usage: "+name+" COMMAND [options]\n") {
			t.Fatalf("%s help: %v %q", name, err, full)
		}
		// 两个名字都写明，xyz 被别的程序占了就用 xyz-memory（RED 第 10 条：不无条件教人打 xyz）
		if !strings.Contains(full, "xyz and xyz-memory are the same program") || !strings.Contains(full, "keep using xyz-memory") {
			t.Fatalf("%s help lacks the two-name note: %q", name, full)
		}
		got, err := runOut(t, "forget", "--help")
		if err != nil || !strings.HasPrefix(got, "usage: "+name+" forget ID") {
			t.Fatalf("%s forget --help: %v %q", name, err, got)
		}
		// 用法错误照样是同一个哨兵错误，打印时才换名字
		_, err = runOut(t, "nosuch")
		if !errors.Is(err, errUsage) || !strings.HasPrefix(branded(err.Error()), "usage: "+name+" COMMAND") {
			t.Fatalf("%s usage error: %v", name, err)
		}
		if msg := branded(errRememberEmpty.Error()); !strings.Contains(msg, "用法："+name+" remember") || !strings.Contains(msg, "Usage: "+name+" remember") {
			t.Fatalf("%s remember hint: %q", name, msg)
		}
		// 安装器靠 --version 这一行认自家程序：两个名字输出必须一样，且以 xyz-memory 开头
		v, err := runOut(t, "--version")
		if err != nil || !strings.HasPrefix(v, "xyz-memory ") {
			t.Fatalf("%s --version: %v %q", name, err, v)
		}
	}
}

// 从 xyz 链接启动时，给 AI 客户端的 MCP 配置写真文件的绝对路径，不写链接（RED 第 10 条）。
func TestMCPConfigUsesResolvedExecutable(t *testing.T) {
	dir := t.TempDir()
	real := filepath.Join(dir, "xyz-memory")
	if err := os.WriteFile(real, []byte("x"), 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "xyz")
	if err := os.Symlink("xyz-memory", link); err != nil {
		t.Skip("symlinks unavailable:", err)
	}
	got, err := resolvedExecutable(func() (string, error) { return link, nil })()
	want, _ := filepath.EvalSymlinks(real)
	if err != nil || got != want {
		t.Fatalf("resolved %q, %v; want %q", got, err, want)
	}
	if _, err := resolvedExecutable(func() (string, error) { return "", errors.New("no exe") })(); err == nil {
		t.Fatal("lost the executable error")
	}
}
