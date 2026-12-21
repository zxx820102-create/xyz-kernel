package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// 页面和 413 给「直接复制」的命令，开头必须是正在运行的程序的绝对路径：
// 安装器、下载版、源码构建的程序都不在 PATH 里，写裸名 xyz-memory 照抄会「找不到命令」。
func TestTooBigCommandStartsWithAbsoluteExecutable(t *testing.T) {
	exe, err := resolvedExecutable(os.Executable)()
	if err != nil || !filepath.IsAbs(exe) {
		t.Fatalf("test executable: %q %v", exe, err)
	}
	msg := tooBigMessage("/x/my vault")
	if !strings.Contains(msg, "\n"+shellQuote(exe)+" import-folder ") {
		t.Fatalf("command does not start with the running program's absolute path %s:\n%s", shellQuote(exe), msg)
	}
	if strings.Contains(msg, "\nxyz-memory import-folder") {
		t.Fatalf("command still starts with the bare name:\n%s", msg)
	}
}
