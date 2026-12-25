package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// 页面里的 JS 真的能解析、toBase64 真的能处理大块（字符串匹配的测试看不出语法错误）。
func TestStudioScriptParsesAndEncodesBase64(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not installed")
	}
	m := regexp.MustCompile("(?s)<script>(.*)</script>").FindStringSubmatch(studioScript)
	if m == nil {
		t.Fatal("no <script> block")
	}
	dir := t.TempDir()
	page := filepath.Join(dir, "page.js")
	if err := os.WriteFile(page, []byte(m[1]), 0o600); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command(node, "--check", page).CombinedOutput(); err != nil {
		t.Fatalf("Studio script does not parse: %v\n%s", err, out)
	}
	fn := regexp.MustCompile("(?s)function toBase64\\(buf\\) \\{.*?\\n\\}").FindString(m[1])
	if fn == "" {
		t.Fatal("toBase64 not found")
	}
	probe := filepath.Join(dir, "probe.js")
	code := fn + `
const big = new Uint8Array(3000000).map((_, i) => i % 251);
const want = Buffer.from(big).toString('base64');
if (toBase64(big.buffer) !== want) { console.error('base64 mismatch'); process.exit(1); }
`
	if err := os.WriteFile(probe, []byte(code), 0o600); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command(node, probe).CombinedOutput(); err != nil {
		t.Fatalf("toBase64 on 3 MB: %v\n%s", err, out)
	}
}

// 搜索时页面要一直说命中几条（不只在封顶时），上面的统计行要写明是库里总数；对话标题随结果显示，且只用 textContent。
func TestStudioShowsHitCountAndTitle(t *testing.T) {
	for _, k := range []string{"hits:"} {
		if strings.Count(studioScript, "\n    "+k) != 2 {
			t.Errorf("i18n key %s must exist in both zh and en", k)
		}
	}
	for _, want := range []string{"库里共", "in the library", "T().hits(d.matched"} {
		if !strings.Contains(studioScript, want) {
			t.Errorf("Studio script lacks %q", want)
		}
	}
	if !strings.Contains(studioScript, "m.title") {
		t.Error("the result row must show the conversation title")
	}
	if !strings.Contains(studioScript, "where.textContent = [when(m.time)") || !strings.Contains(studioScript, "m.title ? '《' + m.title + '》' : ''") || strings.Contains(studioHTML, "innerHTML") {
		t.Error("titles come from an export: set them with textContent, never innerHTML")
	}
}
