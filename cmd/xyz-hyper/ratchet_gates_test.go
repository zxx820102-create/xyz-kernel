package main

// TT-12 counter-example tests: gates may only tighten.
// Each test plants a regression that the gate MUST refuse; they were written (and
// seen red) before the gate code existed.

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

const ttModule = "github.com/zxx820102-create/xyz-kernel"

func ttCovOutput(kernel, hyper, healing string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "ok  \t%s/cmd/xyz-hyper\t17.5s\tcoverage: %s%% of statements\n", ttModule, hyper)
	fmt.Fprintf(&b, "\t%s/examples/quickstart\t\tcoverage: 0.0%% of statements\n", ttModule)
	fmt.Fprintf(&b, "ok  \t%s/kernel\t3.5s\tcoverage: %s%% of statements\n", ttModule, kernel)
	fmt.Fprintf(&b, "ok  \t%s/kernel/healing\t0.3s\tcoverage: %s%% of statements\n", ttModule, healing)
	return b.String()
}

func runCovcheck(t *testing.T, out, baseline string) (int, string) {
	t.Helper()
	py, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("python3 not available")
	}
	dir := t.TempDir()
	of := filepath.Join(dir, "cov.out")
	bf := filepath.Join(dir, "cov.baseline")
	if err := os.WriteFile(of, []byte(out), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(bf, []byte(baseline), 0o600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(py, "-B", filepath.Join("..", "..", "scripts", "covcheck.py"), of, bf)
	res, _ := cmd.CombinedOutput()
	code := 0
	if cmd.ProcessState != nil {
		code = cmd.ProcessState.ExitCode()
	}
	return code, string(res)
}

const ttBaseline = "kernel\t89.7\ncmd/xyz-hyper\t62.5\nkernel/healing\t95.8\n"

func TestCovcheckPerPackageRatchet(t *testing.T) {
	cases := []struct {
		name                   string
		kernel, hyper, healing string
		wantFail               bool
	}{
		{"hyper 61.9 must fail", "90.0", "61.9", "95.8", true},
		{"hyper 62.1 must pass", "90.0", "62.1", "95.8", false},
		{"hyper 0.0 must fail", "90.0", "0.0", "95.8", true},
		{"healing 95.2 must fail", "90.0", "64.7", "95.2", true},
		{"healing 95.4 must pass", "90.0", "64.7", "95.4", false},
		{"kernel below baseline-0.5 must fail", "89.1", "64.7", "95.8", true},
		{"kernel below hard floor must fail", "84.9", "64.7", "95.8", true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			code, out := runCovcheck(t, ttCovOutput(c.kernel, c.hyper, c.healing), ttBaseline)
			if c.wantFail && code == 0 {
				t.Fatalf("gate let a regression through:\n%s", out)
			}
			if !c.wantFail && code != 0 {
				t.Fatalf("gate refused a healthy run:\n%s", out)
			}
		})
	}
}

func TestCovcheckMissingOrUnlistedPackageFails(t *testing.T) {
	missing := strings.ReplaceAll(ttCovOutput("90.0", "64.7", "95.8"),
		"ok  \t"+ttModule+"/cmd/xyz-hyper\t17.5s\tcoverage: 64.7% of statements\n", "")
	if code, out := runCovcheck(t, missing, ttBaseline); code == 0 {
		t.Fatalf("a baseline package with no coverage line must fail:\n%s", out)
	}
	extra := ttCovOutput("90.0", "64.7", "95.8") +
		"ok  \t" + ttModule + "/internal/newpkg\t0.1s\tcoverage: 0.0% of statements\n"
	if code, out := runCovcheck(t, extra, ttBaseline); code == 0 {
		t.Fatalf("a package with a coverage line but no baseline and no exemption must fail:\n%s", out)
	}
	if code, out := runCovcheck(t, ttCovOutput("90.0", "64.7", "95.8"), "89.7\n"); code == 0 {
		t.Fatalf("the old one-number baseline must be refused:\n%s", out)
	}
}

func TestLiveCoverageBaselineOnlyRises(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "coverage.baseline"))
	if err != nil {
		t.Fatal(err)
	}
	floor := map[string]float64{"kernel": 89.7, "cmd/xyz-hyper": 62.5}
	got := map[string]float64{}
	for _, ln := range strings.Split(string(raw), "\n") {
		f := strings.Fields(ln)
		if len(f) < 2 || strings.HasPrefix(f[0], "#") {
			continue
		}
		var v float64
		if _, err := fmt.Sscanf(f[1], "%g", &v); err != nil {
			t.Fatalf("bad baseline line %q", ln)
		}
		got[f[0]] = v
	}
	for pkg, min := range floor {
		if v, ok := got[pkg]; !ok || v < min {
			t.Fatalf("coverage.baseline[%s]=%v (present=%v), must be >= %v: baselines only rise", pkg, v, ok, min)
		}
	}
}

func ttBash(t *testing.T) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("bash script")
	}
	b, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("bash not available")
	}
	return b
}

func runDeadcodeCompare(t *testing.T, baseline, current string) (int, string) {
	t.Helper()
	bash := ttBash(t)
	dir := t.TempDir()
	bf := filepath.Join(dir, "deadcode.baseline")
	cf := filepath.Join(dir, "current.txt")
	_ = os.WriteFile(bf, []byte(baseline), 0o600)
	_ = os.WriteFile(cf, []byte(current), 0o600)
	cmd := exec.Command(bash, filepath.Join("..", "..", "scripts", "deadcode_check.sh"), "--compare", cf, bf)
	res, _ := cmd.CombinedOutput()
	code := -1
	if cmd.ProcessState != nil {
		code = cmd.ProcessState.ExitCode()
	}
	return code, string(res)
}

func TestDeadcodeBaselineOnlyShrinks(t *testing.T) {
	base := "kernel/a.go: unreachable func: Old\nkernel/b.go: unreachable func: T.Method\n"
	// same set but every line number moved: must pass (positions are not identity)
	if code, out := runDeadcodeCompare(t, base,
		"kernel/b.go:90:2: unreachable func: T.Method\nkernel/a.go:7:6: unreachable func: Old\n"); code != 0 {
		t.Fatalf("moved line numbers must not fail (code %d):\n%s", code, out)
	}
	// fewer: pass
	if code, out := runDeadcodeCompare(t, base, "kernel/a.go:7:6: unreachable func: Old\n"); code != 0 {
		t.Fatalf("a shrinking set must pass (code %d):\n%s", code, out)
	}
	// one new unreachable function: must fail
	if code, out := runDeadcodeCompare(t, base,
		"kernel/a.go:7:6: unreachable func: Old\nkernel/b.go:9:6: unreachable func: T.Method\nkernel/c.go:3:6: unreachable func: Fresh\n"); code != 1 {
		t.Fatalf("a new unreachable function must fail with 1 (code %d):\n%s", code, out)
	}
}

func TestDeadcodeSkipsWhenProxyUnavailable(t *testing.T) {
	bash := ttBash(t)
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("go not available")
	}
	mod := t.TempDir() // empty module cache forces a download, which GOPROXY=off refuses
	script, err := filepath.Abs(filepath.Join("..", "..", "scripts", "deadcode_check.sh"))
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(bash, script)
	cmd.Env = append(os.Environ(), "GOPROXY=off", "GOMODCACHE="+mod, "GOFLAGS=-mod=mod")
	res, _ := cmd.CombinedOutput()
	code := -1
	if cmd.ProcessState != nil {
		code = cmd.ProcessState.ExitCode()
	}
	if code != 0 || !strings.Contains(string(res), "SKIP") {
		t.Fatalf("offline must exit 0 and print SKIP (code %d):\n%s", code, res)
	}
}

// runDeadcodeWithFakeGo runs the real script with a stand-in `go` first on PATH whose `go run` writes
// stderr and exits non-zero, so the tool-failed branch is exercised without a network.
func runDeadcodeWithFakeGo(t *testing.T, stderr string) (int, string) {
	t.Helper()
	bash := ttBash(t)
	bin := t.TempDir()
	fake := "#!/bin/sh\nprintf '%s\\n' '" + stderr + "' >&2\nexit 3\n"
	if err := os.WriteFile(filepath.Join(bin, "go"), []byte(fake), 0o700); err != nil {
		t.Fatal(err)
	}
	script, err := filepath.Abs(filepath.Join("..", "..", "scripts", "deadcode_check.sh"))
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(bash, script)
	cmd.Env = append(os.Environ(), "PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	res, _ := cmd.CombinedOutput()
	code := -1
	if cmd.ProcessState != nil {
		code = cmd.ProcessState.ExitCode()
	}
	return code, string(res)
}

// Only a network or proxy failure may SKIP. If the tool itself breaks (not offline), the gate must fail
// closed, otherwise a broken tool silently waves everything through (red-team mutation M10).
func TestDeadcodeToolFailureFailsClosed(t *testing.T) {
	code, out := runDeadcodeWithFakeGo(t, "deadcode: internal error: bad type assertion in analysis")
	if code != 1 || !strings.Contains(out, "DEADCODE FAIL") || strings.Contains(out, "SKIP") {
		t.Fatalf("a non-network tool failure must exit 1 with DEADCODE FAIL (code %d):\n%s", code, out)
	}
	code, out = runDeadcodeWithFakeGo(t, "dial tcp: lookup proxy.golang.org: no such host")
	if code != 0 || !strings.Contains(out, "SKIP") {
		t.Fatalf("a network failure must still SKIP with exit 0 (code %d):\n%s", code, out)
	}
}

// ---- claims lint ----

func ttMiniRepo(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	must := func(rel, body string) {
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, rel := range []string{"AGENTS.md", "CLAUDE.md", "GEMINI.md", "llms.txt",
		".github/copilot-instructions.md", "docs/GOOD-FIRST-TASKS.md", "docs/CONTRIBUTE-BY-ROLE.md",
		"verifiers/python/verify_xyz_v2.py", "verifiers/rust/verify_xyz_v2.rs",
		"verifiers/web/xyz-browser-verifier.html"} {
		must(rel, "x\n")
	}
	must("TASKS.json", `{"schema":"s","tasks":[{"id":"A"}]}`)
	must("go.mod", "module demo\n\ngo 1.22\n")
	must("kernel/k.go", "package kernel\n")
	must("README.md", "# demo\n")
	must("SECURITY.md", "# sec\n")
	terms, err := os.ReadFile(filepath.Join("..", "..", "docs", "claim-terms.tsv"))
	if err != nil {
		t.Fatal(err)
	}
	must("docs/claim-terms.tsv", string(terms))
	must("cmd/xyz-hyper/a.go", "package main\n\nconst ok = 12\n")
	return root
}

func ttWrite(t *testing.T, root, rel, body string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func ttGate(t *testing.T, root string) GateResult {
	t.Helper()
	res, err := RunHardGate(root)
	if err != nil {
		t.Fatalf("RunHardGate: %v", err)
	}
	return res
}

func TestClaimsLintMiniRepoCleanPasses(t *testing.T) {
	if res := ttGate(t, ttMiniRepo(t)); !res.Passed() {
		t.Fatalf("clean mini repo must pass: %+v", res)
	}
}

func TestClaimsLintCatchesUnregisteredNumber(t *testing.T) {
	root := ttMiniRepo(t)
	ttWrite(t, root, "cmd/xyz-hyper/map.go", "package main\n\nconst boast = \"13,641 lines\"\n")
	if res := ttGate(t, root); res.Passed() {
		t.Fatal("an unregistered 4+ digit literal in cmd/ must fail the gate")
	}
	ttWrite(t, root, "docs/claims.tsv",
		"主张\t文件:行\t出处\t状态\n13,641\tcmd/xyz-hyper/map.go:3\t-\t无出处·待维护者定措辞\n")
	if res := ttGate(t, root); !res.Passed() {
		t.Fatalf("a registered literal must pass while under the cap: %+v", res)
	}
	// take the row away again: red again
	ttWrite(t, root, "docs/claims.tsv", "主张\t文件:行\t出处\t状态\n")
	if res := ttGate(t, root); res.Passed() {
		t.Fatal("removing the registry row must fail the gate")
	}
}

// The number rule starts at four digits: a plain "5391 倍" is a claim a reader can quote, so it must be
// registered; three digits are ordinary constants and stay free. Pins the boundary against loosening it
// to five digits (red-team mutation M9).
func TestClaimsLintNumberRuleStartsAtFourDigits(t *testing.T) {
	for _, c := range []struct {
		body string
		fail bool
	}{
		{"package main\n\nconst boast = \"5391 倍\"\n", true},
		{"package main\n\nconst boast = \"1000 次\"\n", true},
		{"package main\n\nconst boast = \"53910 倍\"\n", true},
		{"package main\n\nconst small = \"539 倍\"\n", false},
	} {
		root := ttMiniRepo(t)
		ttWrite(t, root, "cmd/xyz-hyper/num.go", c.body)
		res := ttGate(t, root)
		if c.fail && res.Passed() {
			t.Fatalf("an unregistered number of four or more digits must fail the gate: %q", c.body)
		}
		if !c.fail && !res.Passed() {
			t.Fatalf("a three-digit number must stay free: %q (%+v)", c.body, res)
		}
	}
}

func TestClaimsLintCatchesPromoWords(t *testing.T) {
	for _, c := range []struct{ file, body string }{
		{"README.md", "A kernel with nanosecond storage.\n"},
		{"README.md", "7 modules, 0 functional orphan islands\n"},
		{"SECURITY.md", "rejections are fuzz-tested continuously\n"},
		{"cmd/xyz-hyper/b.go", "package main\n\n// edges that " + "ACTUAL" + "LY executed\n"},
		{"cmd/xyz-hyper/c.go", "package main\n\nconst s = \"0 alloc 38ns\"\n"},
	} {
		root := ttMiniRepo(t)
		ttWrite(t, root, c.file, c.body)
		if res := ttGate(t, root); res.Passed() {
			t.Fatalf("unsourced promo wording in %s must fail: %q", c.file, c.body)
		}
	}
}

func TestClaimsLintSourcedRowNeedsRealTest(t *testing.T) {
	root := ttMiniRepo(t)
	ttWrite(t, root, "cmd/xyz-hyper/map.go", "package main\n\nconst boast = \"13,641 lines\"\n")
	ttWrite(t, root, "docs/claims.tsv",
		"主张\t文件:行\t出处\t状态\n13,641\tcmd/xyz-hyper/map.go:3\tTestNoSuchProof\t有出处\n")
	if res := ttGate(t, root); res.Passed() {
		t.Fatal("a 有出处 row pointing at a test that does not exist must fail")
	}
	ttWrite(t, root, "cmd/xyz-hyper/proof_test.go", "package main\n\nimport \"testing\"\n\nfunc TestNoSuchProof(t *testing.T) {}\n")
	if res := ttGate(t, root); !res.Passed() {
		t.Fatalf("a 有出处 row with an existing test must pass: %+v", res)
	}
}

func TestClaimsLintUnsourcedCountOnlyShrinks(t *testing.T) {
	root := ttMiniRepo(t)
	var b strings.Builder
	b.WriteString("主张\t文件:行\t出处\t状态\n")
	for i := 0; i <= claimsUnsourcedCap; i++ {
		fmt.Fprintf(&b, "x%d\tREADME.md:1\t-\t无出处·待维护者定措辞\n", i)
	}
	ttWrite(t, root, "docs/claims.tsv", b.String())
	if res := ttGate(t, root); res.Passed() {
		t.Fatalf("more than %d unsourced rows must fail", claimsUnsourcedCap)
	}
}

func TestLiveRepoClaimsAllRegistered(t *testing.T) {
	root := filepath.Join("..", "..")
	if _, err := os.Stat(filepath.Join(root, "docs", "claims.tsv")); err != nil {
		t.Fatalf("docs/claims.tsv must exist: %v", err)
	}
	res, err := RunHardGate(root)
	if err != nil {
		t.Fatal(err)
	}
	if !res.Passed() {
		t.Fatalf("live repo has unregistered claims or leaks: %+v", res)
	}
}

func TestPrivacyLeakTokensCoverLinuxAndWindowsHomes(t *testing.T) {
	for _, body := range []string{
		"path=/" + "home" + "/alice/work\n",
		"path=C:" + `\` + "Users" + `\` + "bob\\x\n",
	} {
		tmp := t.TempDir()
		ttWrite(t, tmp, "leak.md", body)
		leaks, err := CheckRepoPrivacyLeaks(tmp)
		if err != nil || len(leaks) == 0 {
			t.Fatalf("host-path leak not caught for %q (err=%v)", body, err)
		}
	}
}
