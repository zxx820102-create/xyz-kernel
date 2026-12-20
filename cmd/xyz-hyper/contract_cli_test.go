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
