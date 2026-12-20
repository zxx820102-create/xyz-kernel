package main

import (
	"strings"
	"testing"
)

// PIT-Z1220-03: someone who cannot code must learn which Release file to
// download, how to make it run, and that the file name is the command.
func TestReadmeReleaseInstallPath(t *testing.T) {
	files := []string{"xyz-memory-darwin-arm64", "xyz-memory-darwin-amd64", "xyz-memory-windows-amd64.exe", "xyz-memory-linux-amd64"}
	release := readRepoFile(t, ".github/workflows/release.yml")
	for _, f := range files {
		if !strings.Contains(release, "-o dist/"+f+" ") {
			t.Errorf("release.yml no longer builds %s", f)
		}
	}
	shared := append(files, "chmod +x xyz-memory-darwin-arm64", "./xyz-memory-darwin-arm64 start", `.\xyz-memory-windows-amd64.exe start`, "permission denied")
	for name, want := range map[string][]string{
		"README.zh-CN.md": {"### 下载现成程序", "(#下载现成程序)", "「仍要打开」", "「仍要运行」", "SmartScreen", "预发布（alpha）"},
		"README.md":       {"### Download a ready-made program", "(#download-a-ready-made-program)", "Open Anyway", "Run anyway", "SmartScreen", "pre-release (alpha)"},
	} {
		doc := readRepoFile(t, name)
		for _, s := range append(want, shared...) {
			if !strings.Contains(doc, s) {
				t.Errorf("%s lacks %q", name, s)
			}
		}
		// A downloaded file is not on PATH and is not named xyz-memory.
		for _, bad := range []string{"then run `xyz-memory start`", "just run `xyz-memory start`", "直接运行 `xyz-memory start`"} {
			if strings.Contains(doc, bad) {
				t.Errorf("%s still tells Release users %q", name, bad)
			}
		}
	}
}

// PIT-Z1220-01: the published binaries lack forget. Say so next to it.
func TestReadmeForgetNamesReleaseGap(t *testing.T) {
	for name, want := range map[string][]string{
		"README.zh-CN.md": {"v1.0.0-alpha.3 里没有它", "v1.0.0-alpha.4 标签里也没有", "从源码编译", "`drop` 不是删除"},
		"README.md":       {"v1.0.0-alpha.3 binaries do not have it", "neither does the v1.0.0-alpha.4 tag", "build from source", "`drop` in alpha.3 is not deletion"},
	} {
		doc := readRepoFile(t, name)
		_, after, ok := strings.Cut(doc, "`xyz-memory forget <ID>")
		// The note belongs before the next code block (batch import).
		para, _, fenced := strings.Cut(after, "\n```")
		if !ok || !fenced {
			t.Fatalf("%s lost the forget usage line or the block after it", name)
		}
		for _, s := range want {
			if !strings.Contains(para, s) {
				t.Errorf("%s: forget section lacks %q", name, s)
			}
		}
	}
}
