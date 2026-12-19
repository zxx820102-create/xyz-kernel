package main

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zxx820102-create/xyz-kernel/kernel/chain"
)

// A real commit under origin/main lets the tests distinguish changes on the
// branch from unrelated text that already passed review.
func changeRepo(t *testing.T, files map[string]string) string {
	t.Helper()
	root := ttMiniRepo(t)
	t.Setenv("XYZ_REGRESSION_BASE", "")
	gitIn(t, root, "init", "-q")
	gitIn(t, root, "symbolic-ref", "HEAD", "refs/heads/main")
	gitIn(t, root, "config", "core.autocrlf", "false")
	gitIn(t, root, "config", "commit.gpgsign", "false")
	for name, body := range files {
		ttWrite(t, root, name, body)
	}
	gitIn(t, root, "add", ".")
	gitIn(t, root, "commit", "-qm", "base")
	gitIn(t, root, "update-ref", "refs/remotes/origin/main", "HEAD")
	gitIn(t, root, "checkout", "-qb", "feat/test")
	return root
}

func wantGateProblems(t *testing.T, root string, n int, parts ...string) {
	t.Helper()
	res, err := RunHardGate(root)
	if err != nil {
		t.Fatal(err)
	}
	if res.Passed() != (n == 0) || len(res.ClaimProblems) != n {
		t.Fatalf("wanted %d problems, got %+v", n, res)
	}
	msg := strings.Join(res.ClaimProblems, "\n")
	for _, part := range parts {
		if !strings.Contains(msg, part) {
			t.Errorf("missing %q in %q", part, msg)
		}
	}
}

func TestClaimTermsPQC(t *testing.T) {
	const file = "kernel/capsule/pqc.go"
	// The three former comments at lines 9, 19 and 40, assembled to keep
	// the test itself out of the set of new claims.
	const term = "post-" + "quantum"
	lines := make([]string, 40)
	lines[0] = "package capsule"
	lines[8] = "// PQCSignature provides algorithm-agile, self-describing " + term + " signature"
	lines[18] = "// PQCVerifier verifies one " + term + " signature over canonical domain-separated bytes."
	lines[39] = "// AttachPQCSignature appends a validated " + term + " signature slot to c."
	root := changeRepo(t, map[string]string{file: "package capsule\n"})
	ttWrite(t, root, file, strings.Join(lines, "\n"))
	wantGateProblems(t, root, 3, file+":9:", file+":19:", file+":40:", term, "docs/claims.tsv")
	row := func(source, status string) string {
		return fmt.Sprintf("%s\t%s:9\t%s\t%s\n", term, file, source, status)
	}
	reg := "docs/claims.tsv"
	ttWrite(t, root, reg, row("-", "常量·非主张")+row("-", "无出处·待维护者定措辞"))
	wantGateProblems(t, root, 3, "有出处")
	ttWrite(t, root, reg, strings.Repeat(row("TestScope", "有出处"), 3))
	if ttGate(t, root).Passed() {
		t.Fatal("accepted a source that does not exist")
	}
	ttWrite(t, root, "kernel/capsule/pqc_test.go", "package capsule\nimport \"testing\"\nfunc TestScope(t *testing.T) {}\n")
	ttWrite(t, root, reg, strings.Repeat(row("TestScope", "有出处"), 2))
	wantGateProblems(t, root, 1, file+":40:")
	ttWrite(t, root, reg, strings.Repeat(row("TestScope", "有出处"), 3))
	wantGateProblems(t, root, 0)
}

func claimSourceRepo(t *testing.T, source string) string {
	t.Helper()
	root := changeRepo(t, nil)
	const word = "WO" + "RM"
	ttWrite(t, root, "README.md", "# demo\n"+word+"\n")
	ttWrite(t, root, "docs/claims.tsv", word+"\tREADME.md:2\t"+source+"\t有出处\n")
	return root
}

func TestClaimSourceIgnoredDirs(t *testing.T) {
	const proof = "package demo\nimport \"testing\"\nfunc TestGhostSource(t *testing.T) {}\n"
	for _, file := range []string{"testdata/g_test.go", "sub/vendor/pkg/g_test.go"} {
		t.Run(file, func(t *testing.T) {
			root := claimSourceRepo(t, "TestGhostSource")
			ttWrite(t, root, file, proof)
			wantGateProblems(t, root, 2, "is not an existing Test function", "README.md:2:")
			ttWrite(t, root, "sub/g_test.go", proof)
			wantGateProblems(t, root, 0)
		})
	}
}

func TestClaimSourceRawString(t *testing.T) {
	root := claimSourceRepo(t, "TestRawGhost")
	const file = "cmd/xyz-hyper/g_test.go"
	const decl = "func TestRawGhost(t *testing.T) {}\n"
	const code = "package main\nimport \"testing\"\nvar _ *testing.T\n" +
		"const text = `\n" + decl + "`\n/*\n" + decl + "*/\n"
	ttWrite(t, root, file, code)
	wantGateProblems(t, root, 2, "is not an existing Test function", "README.md:2:")
	ttWrite(t, root, file, code+decl)
	wantGateProblems(t, root, 0)
}

func TestClaimSourceSignature(t *testing.T) {
	root := t.TempDir()
	ttWrite(t, root, "proof_test.go", `package demo
import "testing"
type helper struct{}
func (helper) TestMethod(t *testing.T) {}
func TestNoArgs() {}
func TestTwo(a, b *testing.T) {}
func TestValue(t testing.T) {}
func TestWrong(t *testing.M) {}
func TestReturn(t *testing.T) int { return 0 }
func TestGeneric[P any](t *testing.T) {}
func Testlower(t *testing.T) {}
func TestNoBody(t *testing.T)
func TestProof(t *testing.T) {}
`)
	ttWrite(t, root, "alias_test.go", "package demo\nimport tt \"testing\"\nfunc TestAlias(*tt.T) {}\n")
	ttWrite(t, root, "dot_test.go", "package demo\nimport . \"testing\"\nfunc TestDot(t *T) {}\n")
	ttWrite(t, root, "other_test.go", "package demo\nimport testing \"demo/mock\"\nfunc TestMock(t *testing.T) {}\n")
	ttWrite(t, root, "_hidden_test.go", "package demo\nimport \"testing\"\nfunc TestHidden(t *testing.T) {}\n")
	ttWrite(t, root, "broken_test.go", "package demo\nimport \"testing\"\nfunc TestBroken(t *testing.T) {}\nfunc (\n")
	names := repoTestNames(root)
	if len(names) != 3 || !names["TestProof"] || !names["TestAlias"] || !names["TestDot"] {
		t.Fatalf("unexpected test declarations: %v", names)
	}
}

func TestClaimTermsChangeScope(t *testing.T) {
	const file = "docs/示例 file.txt"
	const phrase = "企业" + "级"
	const old = "old " + phrase + "\n"
	root := changeRepo(t, map[string]string{file: old})
	wantGateProblems(t, root, 0)
	ttWrite(t, root, file, old+"++"+phrase+" "+phrase+"\n")
	wantGateProblems(t, root, 2, file+":2:")
	gitIn(t, root, "add", file)
	wantGateProblems(t, root, 2, file+":2:")
	gitIn(t, root, "commit", "-qm", "first change")
	gitIn(t, root, "commit", "-qm", "follow-up", "--allow-empty")
	wantGateProblems(t, root, 2, file+":2:")
	ttWrite(t, root, "README.zh-CN.md", "Quantum-"+"safe\n")
	ttWrite(t, root, "example_test.go", "// "+phrase+"\n")
	ttWrite(t, root, "nontext.bin", "\x00"+phrase)
	wantGateProblems(t, root, 4, "README.zh-CN.md:1:", "example_test.go:1:")
	ttWrite(t, root, file, "clean\n")
	wantGateProblems(t, root, 2)
}

func TestClaimTermsCountSources(t *testing.T) {
	const word = "军" + "用"
	const file = "docs/old.md"
	const row = word + "\tdocs/old.md:1\tTestScope\t有出处\n"
	root := changeRepo(t, map[string]string{
		file:                      word + "\n",
		"docs/claims.tsv":         row,
		"cmd/xyz-hyper/a_test.go": "package main\nimport \"testing\"\nfunc TestScope(t *testing.T) {}\n",
	})
	terms := filepath.Join(root, "docs", "claim-terms.tsv")
	data, err := os.ReadFile(terms)
	if err != nil {
		t.Fatal(err)
	}
	ttWrite(t, root, "docs/claim-terms.tsv", string(data)+word+"\tA use case needs evidence.\n")
	ttWrite(t, root, file, word+"\nnew "+word+"\n")
	wantGateProblems(t, root, 1, file+":2:")
	ttWrite(t, root, "docs/claims.tsv", row+row)
	wantGateProblems(t, root, 0)
	ttWrite(t, root, file, "updated "+word+"\n")
	ttWrite(t, root, "docs/claims.tsv", row)
	wantGateProblems(t, root, 0)
}

func TestClaimTermsBaseAndPaths(t *testing.T) {
	const term = "mathematically " + "enforced"
	const file = "notes/带 空格.txt"
	root := changeRepo(t, map[string]string{file: "old\n"})
	gitIn(t, root, "update-ref", "-d", "refs/remotes/origin/main")
	ttWrite(t, root, file, "old\n++ "+term+"\n")
	wantGateProblems(t, root, 1, file+":2:")
	gitIn(t, root, "branch", "-m", "main", "renamed")
	if _, err := RunHardGate(root); err == nil || !strings.Contains(err.Error(), "fetch main") {
		t.Fatalf("missing main silently passed: %v", err)
	}
}

func TestGateSourceArchive(t *testing.T) {
	const doc = "docs/history.md"
	const table = "examples/cartridges/history.tsv"
	root := changeRepo(t, map[string]string{
		doc:   "post-" + "quantum\n",
		table: chain.Header + "\n" + cartridgeLine("Z0", "撑"),
	})
	wantGateProblems(t, root, 0)
	raw, err := gateGit(root, "archive", "--format=zip", "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	z, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatal(err)
	}
	pkg := t.TempDir()
	for _, f := range z.File {
		if f.FileInfo().IsDir() {
			continue
		}
		b, err := fs.ReadFile(z, f.Name)
		if err != nil {
			t.Fatal(err)
		}
		ttWrite(t, pkg, f.Name, string(b))
	}
	// Without Git there is no evidence that the two historical lines are new.
	wantGateProblems(t, pkg, 0)
	// Original full-tree rules must still reject an unregistered number.
	ttWrite(t, pkg, "cmd/xyz-hyper/a.go", "package main\nconst boast = 12345\n")
	wantGateProblems(t, pkg, 1, "cmd/xyz-hyper/a.go:2:", "12345")
}

func TestClaimTermsAppendOnly(t *testing.T) {
	const name = "docs/claim-terms.tsv"
	root := changeRepo(t, nil)
	body, err := os.ReadFile(filepath.Join(root, name))
	if err != nil {
		t.Fatal(err)
	}
	s := string(body)
	ttWrite(t, root, name, s+"newPhrase\tAn example that needs supporting evidence.\n")
	wantGateProblems(t, root, 0)
	ttWrite(t, root, "new.txt", "newPhrase\n")
	wantGateProblems(t, root, 1, "newPhrase", "supporting evidence")
	ttWrite(t, root, "new.txt", "ok\n")
	for _, bad := range []string{"", strings.Replace(s, "[Pp]ost", "only", 1), s + "[\tinvalid\n", s + "x\t \n", s + "a*\tzero length\n"} {
		ttWrite(t, root, name, bad)
		res, err := RunHardGate(root)
		if err == nil && res.Passed() {
			t.Fatal("accepted removal or malformed addition to the term list")
		}
	}
	if err := os.Rename(filepath.Join(root, name), filepath.Join(root, "saved")); err != nil {
		t.Fatal(err)
	}
	if res, err := RunHardGate(root); err == nil && res.Passed() {
		t.Fatal("missing policy passed")
	}
}

func cartridgeLine(seg, verdict string) string {
	return seg + "\tk\ta\tb\trelation\tsource\t0\tx\tpage\t1\tgrade\t核\t" + verdict + "\treason\t收\tsentence\n"
}

func TestGateCartridgeVerdict(t *testing.T) {
	const file = "examples/cartridges/一个 案例.tsv"
	const hint = "判词由非作者在复核时填写"
	history := chain.Header + "\n" + cartridgeLine("Z0", "撑")
	root := changeRepo(t, map[string]string{file: history})
	wantGateProblems(t, root, 0)
	ttWrite(t, root, file, history+cartridgeLine("Z1", ""))
	wantGateProblems(t, root, 0)
	ttWrite(t, root, file, history+cartridgeLine("Z1", "撑"))
	wantGateProblems(t, root, 1, file+":3:", hint)
	gitIn(t, root, "add", file)
	gitIn(t, root, "commit", "-qm", "submitted verdict")
	gitIn(t, root, "commit", "--allow-empty", "-qm", "unrelated change")
	wantGateProblems(t, root, 1, file+":3:", hint)
	ttWrite(t, root, file, history+cartridgeLine("Z1", ""))
	wantGateProblems(t, root, 0)
}

func TestGateCartridgeNewFile(t *testing.T) {
	root := changeRepo(t, nil)
	const path = "examples/cartridges/new.tsv"
	header := chain.Header + "\r\n"
	ttWrite(t, root, "examples/other.tsv", cartridgeLine("X", "撑"))
	ttWrite(t, root, path, header+cartridgeLine("X", ""))
	wantGateProblems(t, root, 0)
	ttWrite(t, root, path, header+cartridgeLine("++ example", "撑")+cartridgeLine("seg", "驳")+cartridgeLine("Z", " "))
	wantGateProblems(t, root, 3, path+":2:", path+":3:", path+":4:", "判词由非作者在复核时填写")
	gitIn(t, root, "add", path)
	wantGateProblems(t, root, 3, path+":2:", path+":3:", path+":4:")
	ttWrite(t, root, path, header+strings.Repeat("x\t", 12)+"\r\n")
	wantGateProblems(t, root, 0)
}
