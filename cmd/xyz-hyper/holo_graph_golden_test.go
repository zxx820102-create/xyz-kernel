package main

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// holoFixture writes a small, deterministic Go source tree. Branch counts of the
// hotspot functions are all distinct so the (unstable) hotspot sort has no ties.
func holoFixture(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	files := map[string]string{
		"a.go": `package fx

type Alpha struct{}
type beta struct{}

func Hub() int { return 1 }

func (Alpha) Method() {}

func Heavy(x int) int {
	n := 0
	if x > 0 { n++ }
	if x > 1 { n++ }
	if x > 2 { n++ }
	if x > 3 { n++ }
	if x > 4 { n++ }
	if x > 5 { n++ }
	if x > 6 { n++ }
	if x > 7 { n++ }
	for i := 0; i < x; i++ { n += i }
	return n
}
`,
		"b.go": `package fx

func UseHub() int {
	var a Alpha
	_ = a
	return Hub() + 1
}

func Mid(x int) int {
	n := 0
	if x > 0 { n++ }
	if x > 1 { n++ }
	if x > 2 { n++ }
	for range []int{1, 2} { n++ }
	switch x {
	case 1:
		n++
	case 2:
		n++
	default:
		n--
	}
	return n
}
`,
		"c.go": `package fx

func Other() int { return Hub() + UseHub() }
`,
		"d.go": `package fx

func Leaf() int { return Other() }
`,
		"e.go":      "package fx\n\nfunc Island() int { return 0 }\n",
		"bad.go":    "package fx\nfunc ( {{{\n",
		"a_test.go": "package fx\n\nfunc TestIgnored() { _ = Hub() }\n",
		"notes.txt": "not go\n",
	}
	for n, c := range files {
		if err := os.WriteFile(filepath.Join(dir, n), []byte(c), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(dir, "sub.go"), 0o755); err != nil {
		t.Fatal(err)
	}
	return dir
}

var holoVolatile = []*struct {
	re  *regexp.Regexp
	rep string
}{
	{regexp.MustCompile(`耗时：\*\*[^*]*\*\*`), `耗时：**<DUR>**`},
	{regexp.MustCompile(`生成时间：[^\n]*`), `生成时间：<TIME>`},
	{regexp.MustCompile(`computed in [^\]]*\]`), `computed in <DUR>]`},
	{regexp.MustCompile(`BUILT in \S+ ->`), `BUILT in <DUR> ->`},
}

func holoNormalize(s, outMD string) string {
	s = strings.ReplaceAll(s, outMD, "<OUT>")
	s = strings.ReplaceAll(s, "目录：`001`", "目录：`<SRC>`")
	for _, v := range holoVolatile {
		s = v.re.ReplaceAllString(s, v.rep)
	}
	return s
}

// holoRun runs runHoloCausalGraph capturing stdout; returns normalized stdout and file output.
func holoRun(t *testing.T, srcDir, sym string) (stdout, md string) {
	t.Helper()
	outMD := filepath.Join(t.TempDir(), "holo.md")
	old := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout = w
	done := make(chan string)
	go func() {
		var b bytes.Buffer
		_, _ = io.Copy(&b, r)
		done <- b.String()
	}()
	runHoloCausalGraph(srcDir, sym, outMD)
	_ = w.Close()
	os.Stdout = old
	raw := <-done
	if data, err := os.ReadFile(outMD); err == nil {
		md = holoNormalize(string(data), outMD)
	}
	return holoNormalize(raw, outMD), md
}

// TestHoloCausalGraphGolden locks runHoloCausalGraph's observable output (stdout + report
// file, modulo timing/timestamp) to testdata/holo_golden/. Regenerate with UPDATE_GOLDEN=1.
func TestHoloCausalGraphGolden(t *testing.T) {
	dir := holoFixture(t)
	cases := []struct{ name, sym string }{
		{"full", ""},
		{"query_hub", "Hub"},
		{"query_leaf", "Leaf"},
		{"query_type", "Alpha"},
		{"query_missing", "Nope"},
	}
	for _, c := range cases {
		stdout, md := holoRun(t, dir, c.sym)
		got := "== STDOUT ==\n" + stdout + "== REPORT ==\n" + md
		gp := filepath.Join("testdata", "holo_golden", c.name+".golden")
		if os.Getenv("UPDATE_GOLDEN") != "" {
			if err := os.WriteFile(gp, []byte(got), 0o644); err != nil {
				t.Fatal(err)
			}
			continue
		}
		want, err := os.ReadFile(gp)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		// A Windows checkout can hand us CRLF goldens; compare line-ending agnostically.
		wantText := strings.ReplaceAll(string(want), "\r\n", "\n")
		if wantText != got {
			t.Errorf("%s: output drifted from golden\n--- want ---\n%s\n--- got ---\n%s", c.name, wantText, got)
		}
	}
}
