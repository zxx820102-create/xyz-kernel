package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/zxx820102-create/xyz-kernel/kernel/contract"
	"github.com/zxx820102-create/xyz-kernel/kernel/gf256"
)

// TwinLoopReport summarizes the live state of the Yin (human-facing xyz-memory)
// and Yang (kernel verifier xyz-hyper) twin programs plus their Hourglass bridge.
type TwinLoopReport struct {
	YinHumanOK      bool     `json:"yin_human_ok"`
	YangKernelOK    bool     `json:"yang_kernel_ok"`
	InfinityLoopOK  bool     `json:"infinity_loop_ok"`
	HourglassIssues int      `json:"hourglass_issues"`
	GF256Roundtrip  bool     `json:"gf256_roundtrip_ok"`
	RetentionPlanOK bool     `json:"retention_plan_ok"`
	WeakestPlank    string   `json:"weakest_plank"`
	Blockers        []string `json:"blockers,omitempty"`
}

func cmdTwin(args []string) {
	jsonOut := len(args) >= 3 && args[2] == "--json"
	rep := runTwinLoop(".")
	if jsonOut {
		b, _ := json.MarshalIndent(rep, "", "  ")
		fmt.Println(string(b))
	} else {
		fmt.Printf("XYZ TWIN LOOP (∞): yin_human=%v | yang_kernel=%v | hourglass_issues=%d | gf256=%v | retention=%v\n",
			rep.YinHumanOK, rep.YangKernelOK, rep.HourglassIssues, rep.GF256Roundtrip, rep.RetentionPlanOK)
		fmt.Printf("WEAKEST PLANK: %s\n", rep.WeakestPlank)
	}
	if !rep.InfinityLoopOK {
		os.Exit(1)
	}
}

func runTwinLoop(repoRoot string) TwinLoopReport {
	var rep TwinLoopReport
	ringFindings := runHourglassRingGuard(repoRoot)
	rep.HourglassIssues = len(ringFindings)
	rep.YangKernelOK = rep.HourglassIssues == 0 && fileExists(filepath.Join(repoRoot, "cmd", "xyz-hyper", "main.go"))

	rep.GF256Roundtrip = verifyGF256RecoverySample()
	rep.RetentionPlanOK = verifyRetentionContractSample()
	hasHumanTwin := fileExists(filepath.Join(repoRoot, "cmd", "xyz-memory", "main.go"))
	rep.YinHumanOK = hasHumanTwin && rep.GF256Roundtrip && rep.RetentionPlanOK
	rep.InfinityLoopOK = rep.YinHumanOK && rep.YangKernelOK

	if !rep.YangKernelOK {
		rep.Blockers = append(rep.Blockers, "yang_hourglass_or_hyper_missing")
	}
	if !hasHumanTwin {
		rep.Blockers = append(rep.Blockers, "yin_xyz_memory_missing")
	}
	if !rep.GF256Roundtrip {
		rep.Blockers = append(rep.Blockers, "yin_gf256_recovery_failed")
	}
	if !rep.RetentionPlanOK {
		rep.Blockers = append(rep.Blockers, "yin_retention_contract_failed")
	}
	if len(rep.Blockers) > 0 {
		rep.WeakestPlank = rep.Blockers[0]
	} else {
		rep.WeakestPlank = "external_non_author_real_export_beta_test"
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
	plan, err := contract.EvaluateRetention(recs, 200)
	return err == nil && plan.AdvisoryOnly && len(plan.KeepNoExpiry) == 1 && len(plan.CandidateForget) == 1
}
