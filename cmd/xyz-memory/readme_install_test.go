package main

import (
	"os"
	"strings"
	"testing"
	"unicode/utf8"
)

// PIT-S1221-13／14：安装段一整段挤满；没教终端是什么、怎么打开；没教下次回来。（候选措辞）
func TestReadmeInstallIsThreeShortSteps(t *testing.T) {
	for _, name := range []string{"../../README.zh-CN.md", "../../README.md"} {
		raw, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		lines := strings.Split(string(raw), "\n")
		from, to := -1, -1
		for i, l := range lines {
			if from < 0 && strings.HasPrefix(l, "**安装") {
				from = i
			}
			if from >= 0 && strings.HasPrefix(l, "**名字**") {
				to = i
				break
			}
		}
		if from < 0 || to < 0 {
			t.Fatalf("%s: install block not found", name)
		}
		block := lines[from:to]
		text := strings.Join(block, "\n")
		details := strings.Index(text, "<details>")
		if details < 0 {
			t.Fatalf("%s: long version details must be folded into <details>", name)
		}
		front := text[:details]
		for _, want := range []string{"1. ", "2. ", "3. ", "打开终端", "⌘", "下次回来", "再运行一次", "旧链接", "作废", "XYZ_NO_MODIFY_PATH=1"} {
			if !strings.Contains(front, want) {
				t.Errorf("%s: before <details> must say %q", name, want)
			}
		}
		if i := strings.Index(front, "下次回来"); i < 0 || !strings.Contains(front[i:], "~/.local/bin/xyz-memory start") {
			t.Errorf("%s: the come-back section must also give the full path, for when PATH was not written", name)
		}
		inFence := false
		for _, l := range strings.Split(front, "\n") {
			if strings.HasPrefix(l, "```") {
				inFence = !inFence
			}
			if !inFence && utf8.RuneCountInString(l) > 110 {
				t.Errorf("%s: line too long for a first-time reader (%d chars): %.40s…", name, utf8.RuneCountInString(l), l)
			}
		}
		if !strings.Contains(text[details:], "XYZ_INSTALL_DIR") || !strings.Contains(text[details:], "--force") {
			t.Errorf("%s: the old detail (other directory, --force) must stay inside <details>", name)
		}
	}
	raw, err := os.ReadFile("../../README.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range strings.Split(string(raw), "\n") {
		if strings.HasPrefix(l, "**Install (") {
			for _, want := range []string{"Open a terminal", "Terminal", "run `xyz start` again", "old link"} {
				if !strings.Contains(l, want) {
					t.Errorf("English install paragraph must say %q", want)
				}
			}
			if i := strings.Index(l, "Next time"); i < 0 || !strings.Contains(l[i:], "~/.local/bin/xyz-memory start") {
				t.Errorf("English come-back sentence must give the full path too")
			}
			if utf8.RuneCountInString(l) > 1500 {
				t.Errorf("English install paragraph is still a wall of text: %d chars", utf8.RuneCountInString(l))
			}
		}
	}
}

// PR #47: the README sentence about the desktop bundles must name the files that
// scripts/package_desktop.py really builds. v1.0.0-alpha.6 does not carry them, so every
// line that names one must say from which release on, and the first screen must not name one.
// Once a release has them, move the sentence up and drop the version note here and there.
func TestReadmeDesktopBundlesAreRealAndSaySinceWhen(t *testing.T) {
	raw, err := os.ReadFile("../../scripts/package_desktop.py")
	if err != nil {
		t.Fatal(err)
	}
	script := string(raw)
	zips := []string{"XYZ-macOS-arm64.zip", "XYZ-macOS-amd64.zip", "XYZ-Windows-amd64.zip", "XYZ-Linux-amd64.zip"}
	launchers := []string{"Start-XYZ.command", "XYZ/Start-XYZ.bat", "XYZ/Start-XYZ.sh", "XYZ/XYZ.desktop"}
	for _, name := range zips {
		if tmpl := strings.NewReplacer("-arm64.", "-{arch}.", "-amd64.", "-{arch}.").Replace(name); !strings.Contains(script, tmpl) {
			t.Errorf("scripts/package_desktop.py no longer builds %s (looked for %q)", name, tmpl)
		}
	}
	for _, name := range launchers {
		if !strings.Contains(script, `"`+name+`"`) {
			t.Errorf("scripts/package_desktop.py no longer creates %s", name)
		}
	}
	for doc, since := range map[string]string{"../../README.zh-CN.md": "v1.0.0-alpha.6 之后的版本才有", "../../README.md": "Only in releases after v1.0.0-alpha.6"} {
		raw, err := os.ReadFile(doc)
		if err != nil {
			t.Fatal(err)
		}
		named, download := false, false
		for _, l := range strings.Split(string(raw), "\n") {
			download = download || strings.HasPrefix(l, "### 下载现成程序") || strings.HasPrefix(l, "### Download a ready-made program")
			if !strings.Contains(l, "XYZ-macOS-") && !strings.Contains(l, "XYZ-Windows-") && !strings.Contains(l, "XYZ-Linux-") {
				continue
			}
			named = true
			if !download || !strings.Contains(l, since) {
				t.Errorf("%s: names a bundle the newest release does not have, without saying %q in the download section: %.60s…", doc, since, l)
			}
			for _, w := range append(append([]string{}, zips...), launchers...) {
				if !strings.Contains(strings.ReplaceAll(l, `\`, "/"), w) {
					t.Errorf("%s: the desktop sentence does not name %s", doc, w)
				}
			}
		}
		if !named {
			t.Errorf("%s: the desktop bundles are not mentioned", doc)
		}
	}
}
