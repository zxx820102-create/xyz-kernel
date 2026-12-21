package main

import (
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
)

// docs/RELEASE-RULER.md 里用反引号写出的仓内路径（kernel/、cmd/、scripts/、docs/ 开头）
// 必须真的存在；还没建的目录不能写成「现有范围」。
func TestReleaseRulerPathsExist(t *testing.T) {
	_, self, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("cannot locate test file")
	}
	root := filepath.Join(filepath.Dir(self), "..", "..")
	doc, err := os.ReadFile(filepath.Join(root, "docs", "RELEASE-RULER.md"))
	if err != nil {
		t.Fatal(err)
	}
	re := regexp.MustCompile("`((?:kernel|cmd|scripts|docs)/[A-Za-z0-9_./-]+)`")
	seen := 0
	for _, m := range re.FindAllStringSubmatch(string(doc), -1) {
		seen++
		p := strings.TrimRight(m[1], "/")
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(p))); err != nil {
			t.Errorf("docs/RELEASE-RULER.md names %q but it is not in the repo", m[1])
		}
	}
	if seen == 0 {
		t.Fatal("no repo paths found in docs/RELEASE-RULER.md; the check is not looking at anything")
	}
}
