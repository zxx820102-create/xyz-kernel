package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const (
	testCosmosGolden = "kernel/chain/testdata/frozen.golden"
	testCosmosAt     = "2026-12-19T06:00:00Z"
	testCosmosStart  = "<!-- cosmos-status:begin -->"
	testCosmosEnd    = "<!-- cosmos-status:end -->"
)

func statusPut(t *testing.T, name, data string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(name), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(name, []byte(data), 0644); err != nil {
		t.Fatal(err)
	}
}

func statusGet(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func statusFixture(t *testing.T) string {
	t.Helper()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chdir(wd); err != nil {
			t.Fatal(err)
		}
	})
	for _, name := range []string{"README.md", "README.zh-CN.md"} {
		statusPut(t, name, "intro\n"+testCosmosStart+"\nold\n"+testCosmosEnd+"\noutro\n")
	}
	statusPut(t, "docs/cosmos-status.json", "old")
	statusPut(t, "site/cosmos.html", "untouched")
	row := `"` + strings.Repeat("a", 64) + `":[2,4,"50.0%",3,[0,0],"aaaaaaaaaaaa"]`
	statusPut(t, testCosmosGolden, "{"+row+"}")
	return row
}

func statusRun(t *testing.T, flags ...string) string {
	t.Helper()
	var buf bytes.Buffer
	if err := runChain(append([]string{"status", "--at", testCosmosAt}, flags...), &buf); err != nil {
		t.Fatal(err)
	}
	return buf.String()
}

func TestChainStatusFirstGoldenUpdatesTogether(t *testing.T) {
	old := statusFixture(t)
	statusRun(t, "--portal", "site")
	files := []string{"docs/cosmos-status.md", "README.md", "README.zh-CN.md", "site/ai.txt", "site/site-cand/llms.txt"}
	for _, name := range files {
		if s := statusGet(t, name); !strings.Contains(s, "2/4") || !strings.Contains(s, "50.0%") {
			t.Errorf("%s stale: %s", name, s)
		}
	}
	// The new first member sorts last. Keep the old one to catch map iteration or sorting.
	key := strings.Repeat("f", 64)
	statusPut(t, testCosmosGolden, `{"`+key+`":[7,10,"70.0%",2,[1,0],"ffffffffffff"],`+old+`}`)
	statusPut(t, "h.json", `{"SrcSHA":"`+key+`","Canonical":{"Mode":"B","HumanSteps":5,"Reached":3,"ViaPending":2,"Unreachable":["PRIVATE"]},"LegacyLinks":{"HumanSteps":42}}`)
	out := statusRun(t, "--human-reach", "h.json", "--portal", "site")
	for _, name := range files {
		s := statusGet(t, name)
		for _, want := range []string{"7/10", "70.0%", "ffffffffffff", "1/5", "3/5", "14:00:00", "verify_cosmos_edge.yml"} {
			if !strings.Contains(s, want) {
				t.Errorf("%s missing %q", name, want)
			}
		}
		for _, bad := range []string{"2/4", "50.0%", key, "PRIVATE", "42", "aaaaaa"} {
			if strings.Contains(s, bad) {
				t.Errorf("%s contains %q", name, bad)
			}
		}
		if strings.HasPrefix(name, "README") && (!strings.HasPrefix(s, "intro\n"+testCosmosStart+"\n") || !strings.HasSuffix(s, "\n"+testCosmosEnd+"\noutro\n")) {
			t.Error("changed outside markers", name)
		}
	}
	if !strings.HasPrefix(statusGet(t, "site/ai.txt"), "\uFEFF") {
		t.Fatal("static text without a charset must identify UTF-8")
	}
	raw := statusGet(t, "docs/cosmos-status.json")
	var got map[string]any
	if err := json.Unmarshal([]byte(raw), &got); err != nil {
		t.Fatal(err)
	}
	if len(got) != 7 || got["reachable"] != 7.0 || got["total"] != 10.0 || got["weak_components"] != 2.0 || got["percent"] != "70.0%" || got["sha12"] != "ffffffffffff" || got["as_of"] != "2026-12-19T14:00:00+08:00" {
		t.Fatal(raw)
	}
	h, ok := got["human"].(map[string]any)
	if !ok || len(h) != 3 || h["a"] != 1.0 || h["b"] != 3.0 || h["total"] != 5.0 {
		t.Fatal(raw)
	}
	if raw != statusGet(t, "site/cosmos-status.json") || statusGet(t, "site/ai.txt") != statusGet(t, "site/site-cand/llms.txt") || !strings.Contains(out, "7/10") || strings.Contains(out, "PRIVATE") {
		t.Fatalf("mismatch: %s", out)
	}
}

func statusSnapshot(t *testing.T) map[string]string {
	t.Helper()
	before := map[string]string{}
	for _, path := range []string{"README.md", "README.zh-CN.md", "docs/cosmos-status.json", "docs/cosmos-status.md", "site/cosmos-status.json", "site/ai.txt", "site/site-cand/llms.txt"} {
		before[path] = statusGet(t, path)
	}
	return before
}

func TestChainStatusMissingReportProtectsPublishedCounts(t *testing.T) {
	statusFixture(t)
	key := strings.Repeat("a", 64)
	statusPut(t, "h.json", `{"SrcSHA":"`+key+`","Canonical":{"Mode":"B","HumanSteps":4,"Reached":1,"ViaPending":1}}`)
	statusRun(t, "--portal", "site", "--human-reach", "h.json")
	if !strings.Contains(statusGet(t, "README.md"), "A 0/4") {
		t.Fatal("valid zero was dropped")
	}
	check := func(flags ...string) {
		t.Helper()
		before := statusSnapshot(t)
		args := append([]string{"status", "--at", "2026-12-20T00:00:00Z"}, flags...)
		err := runChain(args, &bytes.Buffer{})
		if err == nil || !strings.Contains(err.Error(), "HUMAN_REACH") {
			t.Errorf("expected a request for HUMAN_REACH, got %v", err)
		}
		for path, want := range before {
			if statusGet(t, path) != want {
				t.Errorf("missing report changed %s", path)
			}
		}
	}
	empty := testCosmosStart + "\n" + testCosmosEnd
	zh := statusGet(t, "README.zh-CN.md")
	statusPut(t, "README.zh-CN.md", empty)
	check()

	// Only the second README still has counts, and the source has advanced.
	statusPut(t, "README.md", empty)
	statusPut(t, "README.zh-CN.md", zh)
	statusPut(t, testCosmosGolden, `{"`+strings.Repeat("b", 64)+`":[3,4,"75.0%",2,[0,0],"bbbbbbbbbbbb"]}`)
	check("--portal", "site")
}

func TestChainStatusNoHumanOnFirstRun(t *testing.T) {
	statusFixture(t)
	statusPut(t, "README.md", "Example B 3/7\n"+statusGet(t, "README.md"))
	statusRun(t, "--portal", "site")
	raw := statusGet(t, "docs/cosmos-status.json")
	if !strings.Contains(raw, `"human": null`) || raw != statusGet(t, "site/cosmos-status.json") {
		t.Fatal(raw)
	}
	names := []string{"docs/cosmos-status.md", "README.md", "README.zh-CN.md", "site/ai.txt", "site/site-cand/llms.txt"}
	for _, name := range names {
		got := statusGet(t, name)
		if strings.Contains(got, "0/4") || strings.Contains(got, "1/4") || (!strings.Contains(got, "未提供") && !strings.Contains(got, "unavailable")) {
			t.Errorf("stale human reading: %s", name)
		}
	}
	before := statusGet(t, "README.md")
	site := statusGet(t, "site/ai.txt")
	statusRun(t)
	if before != statusGet(t, "README.md") || site != statusGet(t, "site/ai.txt") {
		t.Fatal("unstable output")
	}
}

func TestChainStatusRejectsBadInputsBeforeWrite(t *testing.T) {
	key := strings.Repeat("a", 64)
	h := `{"SrcSHA":"` + key + `","Canonical":{"Mode":"B","HumanSteps":4,"Reached":3,"ViaPending":1}}`
	row := `{"` + key + `":[2,4,"50.0%",3,[0,0],"aaaaaaaaaaaa"]}`
	cases := []struct{ name, file, body string }{
		{"samePrefix", "h.json", strings.Replace(h, key, key[:12]+strings.Repeat("b", 52), 1)},
		{"wrongMode", "h.json", strings.Replace(h, `"B"`, `"A"`, 1)},
		{"missingPending", "h.json", strings.Replace(h, `,"ViaPending":1`, "", 1)},
		{"negativePending", "h.json", strings.Replace(h, `:1}`, `:-1}`, 1)},
		{"tooManyPending", "h.json", strings.Replace(h, `:1}`, `:4}`, 1)},
		{"tooManyReached", "h.json", strings.Replace(h, `:3,`, `:5,`, 1)},
		{"tooManyHumanSteps", "h.json", strings.Replace(h, `:4,`, `:5,`, 1)},
		{"emptyGolden", testCosmosGolden, "{}"},
		{"shortDigest", testCosmosGolden, strings.Replace(row, key, key[:12], 1)},
		{"wrongPrefix", testCosmosGolden, strings.Replace(row, key, strings.Repeat("b", 64), 1)},
		{"badPercentage", testCosmosGolden, strings.Replace(row, "50.0%", "56.0%", 1)},
		{"badWeak", testCosmosGolden, strings.Replace(row, ",3,[", ",0,[", 1)},
		{"invalidTotal", testCosmosGolden, strings.Replace(row, "2,4", "0,0", 1)},
		{"invalidReachable", testCosmosGolden, strings.Replace(row, "2,4", "null,4", 1)},
		{"badFirstNoFallback", testCosmosGolden, `{"` + strings.Repeat("b", 64) + `":[] ,` + row[1:]},
		{"truncatedGolden", testCosmosGolden, row[:len(row)-1]},
		{"missingMarker", "README.zh-CN.md", testCosmosStart},
		{"doubledMarker", "README.md", testCosmosStart + testCosmosStart + testCosmosEnd},
		{"invertedMarkers", "README.md", testCosmosEnd + testCosmosStart},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			statusFixture(t)
			statusPut(t, "h.json", h)
			statusPut(t, "site/ai.txt", "old")
			statusPut(t, tc.file, tc.body)
			before := map[string]string{}
			for _, name := range []string{"README.md", "README.zh-CN.md", "docs/cosmos-status.json", "site/ai.txt"} {
				before[name] = statusGet(t, name)
			}
			err := runChain([]string{"status", "--at", testCosmosAt, "--portal", "site", "--human-reach", "h.json"}, &bytes.Buffer{})
			if err == nil {
				t.Fatal("accepted invalid input")
			}
			for name, old := range before {
				if statusGet(t, name) != old {
					t.Errorf("wrote %s", name)
				}
			}
			if _, err := os.Stat("docs/cosmos-status.md"); !os.IsNotExist(err) {
				t.Error("created markdown despite error")
			}
		})
	}
}

func TestChainStatusCLI(t *testing.T) {
	statusFixture(t)
	for _, args := range [][]string{
		{"status", "--at", "bad"},
		{"status", "--at", testCosmosAt, "--portal", "somewhere"},
		{"status", "--at", testCosmosAt, "--human-reach", "missing.json"},
		{"status", "private.tsv"},
	} {
		if runChain(args, &bytes.Buffer{}) == nil {
			t.Errorf("accepted %v", args)
		}
	}
	var out bytes.Buffer
	if err := runChain([]string{"status", "--help"}, &out); err != nil || !strings.Contains(out.String(), "human-reach") {
		t.Fatal(err, out.String())
	}
	if statusGet(t, "docs/cosmos-status.json") != "old" {
		t.Fatal("side effect from failed command or --help")
	}
}

func TestChainStatusReadmeLinksAndStableReplay(t *testing.T) {
	statusFixture(t)
	statusRun(t, "--portal", "site")
	for _, path := range []string{"README.md", "README.zh-CN.md", "docs/cosmos-status.md"} {
		doc := statusGet(t, path)
		for _, target := range []string{"https://uvwxyz.cc.cd/", "https://zxx820102-create.github.io/xyz-portal/cosmos.html", "https://github.com/zxx820102-create/xyz-kernel/issues/new?template=verify_cosmos_edge.yml"} {
			if !strings.Contains(doc, "("+target+")") {
				t.Errorf("%s lacks %s", path, target)
			}
		}
	}
	before := statusSnapshot(t)
	if err := runChain([]string{"status", "--at", "2026-12-19T14:00:00+08:00", "--portal", "site"}, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	for path, want := range before {
		if got := statusGet(t, path); got != want {
			t.Error("different bytes after replay", path)
		}
	}
	if statusGet(t, "site/cosmos.html") != "untouched" {
		t.Fatal("replaced page")
	}
}

func TestChainStatusNonFileTarget(t *testing.T) {
	statusFixture(t)
	if err := os.MkdirAll("site/site-cand/llms.txt", 0755); err != nil {
		t.Fatal(err)
	}
	if err := runChain([]string{"status", "--at", testCosmosAt, "--portal", "site"}, &bytes.Buffer{}); err == nil {
		t.Fatal("accepted directory in place of file")
	}
	if statusGet(t, "docs/cosmos-status.json") != "old" {
		t.Fatal("modified repo despite invalid portal target")
	}
}
