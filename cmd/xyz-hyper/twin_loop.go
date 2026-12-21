package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"

	"github.com/zxx820102-create/xyz-kernel/kernel/contract"
	"github.com/zxx820102-create/xyz-kernel/kernel/gf256"
)

// Exit codes of "xyz-hyper twin": 1 = a check failed, 2 = the repo was not found
// (so no check could run; this says nothing about whether the kernel is healthy).
const (
	twinExitCheckFailed = 1
	twinExitNoRepo      = 2
)

// TwinLoopReport is the result of a small, read-only self-check. It looks at
// three things only: (1) the import-ring rule over kernel/ and cmd/, (2) that
// cmd/xyz-hyper/main.go and cmd/xyz-memory/main.go exist, (3) two built-in
// samples: a split-and-recover of a sample key and a sample retention plan.
// It does not start xyz-memory.
type TwinLoopReport struct {
	MemoryOK        bool     `json:"memory_cmd_ok"`
	HyperOK         bool     `json:"hyper_cmd_ok"`
	AllOK           bool     `json:"all_ok"`
	RingIssues      int      `json:"ring_issues"`
	KeyRecoverOK    bool     `json:"sample_key_recover_ok"`
	RetentionPlanOK bool     `json:"sample_retention_plan_ok"`
	FirstProblem    string   `json:"first_problem,omitempty"`
	Problems        []string `json:"problems,omitempty"`
}

func cmdTwin(args []string) {
	cwd, _ := os.Getwd()
	exe, _ := os.Executable()
	os.Exit(twinMain(args, cwd, exe, os.Stdout, os.Stderr))
}

// twinRepoRoot finds the checkout (folder with go.mod and TASKS.json), first
// from the current directory, then from where the binary lives.
func twinRepoRoot(cwd, exe string) string {
	if root := findRepoRoot(cwd); root != "" {
		return root
	}
	if exe == "" {
		return ""
	}
	return findRepoRoot(filepath.Dir(exe))
}

func twinMain(args []string, cwd, exe string, stdout, stderr io.Writer) int {
	jsonOut := len(args) >= 3 && args[2] == "--json"
	root := twinRepoRoot(cwd, exe)
	if root == "" {
		fmt.Fprintln(stderr, "twin: could not find an xyz-kernel checkout (a folder holding go.mod and TASKS.json) from here or from the binary's folder.")
		fmt.Fprintln(stderr, "twin: no check was run, so this says nothing about the kernel. cd into your xyz-kernel checkout and run it again.")
		return twinExitNoRepo
	}
	rep := runTwinLoop(root)
	if jsonOut {
		b, _ := json.MarshalIndent(rep, "", "  ")
		fmt.Fprintln(stdout, string(b))
	} else {
		fmt.Fprintf(stdout, "SELF-CHECK in %s: memory_cmd=%v | hyper_cmd=%v | ring_issues=%d | sample_key_recover=%v | sample_retention_plan=%v\n",
			root, rep.MemoryOK, rep.HyperOK, rep.RingIssues, rep.KeyRecoverOK, rep.RetentionPlanOK)
		if rep.FirstProblem != "" {
			fmt.Fprintf(stdout, "FIRST PROBLEM: %s\n", rep.FirstProblem)
		}
	}
	if !rep.AllOK {
		return twinExitCheckFailed
	}
	return 0
}

func runTwinLoop(repoRoot string) TwinLoopReport {
	var rep TwinLoopReport
	rep.RingIssues = len(runHourglassRingGuard(repoRoot))
	hasHyper := fileExists(filepath.Join(repoRoot, "cmd", "xyz-hyper", "main.go"))
	hasMemory := fileExists(filepath.Join(repoRoot, "cmd", "xyz-memory", "main.go"))
	rep.KeyRecoverOK = verifyGF256RecoverySample()
	rep.RetentionPlanOK = verifyRetentionContractSample()

	rep.HyperOK = hasHyper && rep.RingIssues == 0
	rep.MemoryOK = hasMemory && rep.KeyRecoverOK && rep.RetentionPlanOK
	rep.AllOK = rep.HyperOK && rep.MemoryOK

	if !hasHyper {
		rep.Problems = append(rep.Problems, "hyper_cmd_missing")
	}
	if rep.RingIssues > 0 {
		rep.Problems = append(rep.Problems, "ring_import_violation")
	}
	if !hasMemory {
		rep.Problems = append(rep.Problems, "memory_cmd_missing")
	}
	if !rep.KeyRecoverOK {
		rep.Problems = append(rep.Problems, "sample_key_recover_failed")
	}
	if !rep.RetentionPlanOK {
		rep.Problems = append(rep.Problems, "sample_retention_plan_failed")
	}
	if len(rep.Problems) > 0 {
		rep.FirstProblem = rep.Problems[0]
	}
	return rep
}

func verifyGF256RecoverySample() bool {
	secret := []byte("xyz-twin-2of3-synthetic-key-0123")
	shards, origLen, err := gf256.Encode(secret, 2, 1)
	if err != nil || len(shards) != 3 {
		return false
	}
	recovered, err := gf256.Decode(map[int][]byte{0: shards[0], 2: shards[2]}, 2, 1, origLen)
	return err == nil && bytes.Equal(recovered, secret)
}

func verifyRetentionContractSample() bool {
	recs := []contract.RetentionRecord{
		{ID: "keep-1", Tier: "L0_no_expiry", CreatedAtUnix: 100, Bytes: 32, Reason: "core"},
		{ID: "forget-1", Tier: "L3_forget", CreatedAtUnix: 100, Bytes: 16, Reason: "owner_forget"},
	}
	return retentionPlanMatches(recs, 200, []string{"keep-1"}, []string{"forget-1"})
}

// retentionPlanMatches reports whether the plan for recs has exactly the wanted
// keep and forget-candidate ids and is advisory-only.
func retentionPlanMatches(recs []contract.RetentionRecord, now int64, wantKeep, wantForget []string) bool {
	plan, err := contract.EvaluateRetention(recs, now)
	return err == nil && plan.AdvisoryOnly &&
		slices.Equal(plan.KeepNoExpiry, wantKeep) &&
		slices.Equal(plan.CandidateForget, wantForget)
}
