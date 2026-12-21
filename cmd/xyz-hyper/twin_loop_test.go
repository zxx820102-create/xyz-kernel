package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zxx820102-create/xyz-kernel/kernel/contract"
)

func mkMain(t *testing.T, root, cmd string) {
	t.Helper()
	dir := filepath.Join(root, "cmd", cmd)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte("package main\n"), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestRunTwinLoopRepoRoot(t *testing.T) {
	rep := runTwinLoop("../..")
	if !rep.AllOK || !rep.MemoryOK || !rep.HyperOK {
		t.Fatalf("expected green self-check at repo root, got %+v", rep)
	}
	if !rep.KeyRecoverOK || !rep.RetentionPlanOK || rep.RingIssues != 0 {
		t.Fatalf("unexpected details: %+v", rep)
	}
	// A green run must not carry any conclusion text.
	if rep.FirstProblem != "" || len(rep.Problems) != 0 {
		t.Fatalf("green run must report no problem, got %+v", rep)
	}
}

func TestRunTwinLoopEitherSideBrokenFails(t *testing.T) {
	empty := t.TempDir()
	rep := runTwinLoop(empty)
	if rep.AllOK || rep.MemoryOK || rep.HyperOK || len(rep.Problems) < 2 || rep.FirstProblem == "" {
		t.Fatalf("expected failure with explicit problems on empty dir, got %+v", rep)
	}

	// Only hyper present: memory side is broken, so the whole check must fail.
	onlyHyper := t.TempDir()
	mkMain(t, onlyHyper, "xyz-hyper")
	rep2 := runTwinLoop(onlyHyper)
	if !rep2.HyperOK || rep2.MemoryOK || rep2.AllOK || rep2.FirstProblem != "memory_cmd_missing" {
		t.Fatalf("expected memory_cmd_missing and AllOK=false, got %+v", rep2)
	}

	// Only memory present: hyper side is broken, so the whole check must fail.
	onlyMemory := t.TempDir()
	mkMain(t, onlyMemory, "xyz-memory")
	rep3 := runTwinLoop(onlyMemory)
	if !rep3.MemoryOK || rep3.HyperOK || rep3.AllOK || rep3.FirstProblem != "hyper_cmd_missing" {
		t.Fatalf("expected hyper_cmd_missing and AllOK=false, got %+v", rep3)
	}

	// Both present: passes.
	both := t.TempDir()
	mkMain(t, both, "xyz-hyper")
	mkMain(t, both, "xyz-memory")
	if rep4 := runTwinLoop(both); !rep4.AllOK {
		t.Fatalf("expected AllOK with both present, got %+v", rep4)
	}
}

func TestRetentionPlanMatchesIsStrict(t *testing.T) {
	keep := contract.RetentionRecord{ID: "keep-1", Tier: "L0_no_expiry", CreatedAtUnix: 100, Bytes: 32, Reason: "core"}
	forget := contract.RetentionRecord{ID: "forget-1", Tier: "L3_forget", CreatedAtUnix: 100, Bytes: 16, Reason: "owner_forget"}
	both := []contract.RetentionRecord{keep, forget}
	if !retentionPlanMatches(both, 200, []string{"keep-1"}, []string{"forget-1"}) {
		t.Fatal("correct expectation must match")
	}
	// No forget candidate in the records: expecting one must fail.
	if retentionPlanMatches([]contract.RetentionRecord{keep}, 200, []string{"keep-1"}, []string{"forget-1"}) {
		t.Fatal("expected a forget candidate that is not there must not match")
	}
	// A forget candidate that is not wanted must fail too.
	if retentionPlanMatches(both, 200, []string{"keep-1"}, nil) {
		t.Fatal("an unexpected forget candidate must not match")
	}
	if retentionPlanMatches(both, 200, []string{"other"}, []string{"forget-1"}) {
		t.Fatal("wrong keep id must not match")
	}
	if !verifyRetentionContractSample() || !verifyGF256RecoverySample() {
		t.Fatal("built-in samples must pass")
	}
}

func TestTwinMainOutsideRepoSaysSoAndUsesOwnExitCode(t *testing.T) {
	outside := t.TempDir()
	var out, errb bytes.Buffer
	code := twinMain([]string{"xyz-hyper", "twin"}, outside, filepath.Join(outside, "bin", "xyz-hyper"), &out, &errb)
	if code != twinExitNoRepo {
		t.Fatalf("expected exit %d outside a checkout, got %d", twinExitNoRepo, code)
	}
	if out.Len() != 0 {
		t.Fatalf("nothing should be reported as a check result, got %q", out.String())
	}
	msg := errb.String()
	if !strings.Contains(msg, "could not find an xyz-kernel checkout") || !strings.Contains(msg, "no check was run") {
		t.Fatalf("message must name the real reason, got %q", msg)
	}
	if strings.Contains(msg, "missing") || strings.Contains(msg, "broken") {
		t.Fatalf("must not claim the kernel is broken, got %q", msg)
	}
}

func TestTwinMainInsideRepoIsGreenAndPlain(t *testing.T) {
	var out, errb bytes.Buffer
	code := twinMain([]string{"xyz-hyper", "twin"}, "../..", "", &out, &errb)
	if code != 0 {
		t.Fatalf("expected exit 0 in repo, got %d (%s %s)", code, out.String(), errb.String())
	}
	for _, bad := range []string{"Yin", "Yang", "∞", "WEAKEST", "external_non_author"} {
		if strings.Contains(out.String(), bad) {
			t.Fatalf("output must not contain %q: %s", bad, out.String())
		}
	}
	if strings.Contains(out.String(), "FIRST PROBLEM") {
		t.Fatalf("green run must not print a problem line: %s", out.String())
	}
}
