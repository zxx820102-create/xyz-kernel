package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/zxx820102-create/xyz-kernel/kernel/contract"
)

func TestContractCLIRetentionAndCheck(t *testing.T) {
	p := filepath.Join(t.TempDir(), "recs.json")
	payload := `[{"id":"r1","tier":"L0_no_expiry","created_at_unix":100,"bytes":64,"reason":"core"},{"id":"r2","tier":"L3_forget","created_at_unix":100,"bytes":32,"reason":"erased"}]`
	if err := os.WriteFile(p, []byte(payload), 0o600); err != nil {
		t.Fatal(err)
	}
	plan, err := runContractRetention(p, 200)
	if err != nil {
		t.Fatalf("runContractRetention: %v", err)
	}
	if !plan.AdvisoryOnly || len(plan.KeepNoExpiry) != 1 || len(plan.CandidateForget) != 1 {
		t.Fatalf("unexpected plan: %+v", plan)
	}
	single := `{"id":"r1","tier":"L0_no_expiry","created_at_unix":100,"bytes":64,"reason":"core"}`
	if _, err := contract.ValidateBytes("retention", []byte(single)); err != nil {
		t.Fatalf("ValidateBytes retention: %v", err)
	}
}

func TestContractCLIContinuity(t *testing.T) {
	p := filepath.Join(t.TempDir(), "handoff.json")
	payload := `{"conversation_id":"saturday-tree","requested_start":22109,"requested_end":22112,"revisions":[{"archive":{"archive_id":"short","source_sha256":"a1","total_lines":8425},"seq":1,"readable":true,"facts":{"place":"North Gate","time":"09:00"}}]}`
	if err := os.WriteFile(p, []byte(payload), 0o600); err != nil {
		t.Fatal(err)
	}
	verdict, err := runContractContinuity(p)
	if err != nil {
		t.Fatalf("runContractContinuity: %v", err)
	}
	if verdict.Status != contract.ContinuityNeedsConfirmation || verdict.Range == nil || verdict.Range.Status != contract.RangeTruncated {
		t.Fatalf("unexpected verdict: %+v", verdict)
	}
}
