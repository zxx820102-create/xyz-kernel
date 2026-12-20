package contract

import (
	"strings"
	"testing"
)

func TestXYZSeedV1Validation(t *testing.T) {
	valid := XYZSeedV1{
		SchemaVersion:     SeedSchemaV1,
		Identity:          "xyz-kernel local core",
		TruthBoundary:     "local CLI, files, and tests decide truth; external prose is candidate only",
		NextBoundedAction: "verify feat/seed-proof-evidence-v1 gates",
		UnloadRule:        "clear working context only after receipt is written",
		CurrentEntropyStateFlags: EntropyStateFlags{
			TerminationReason:    "bounded_step_complete",
			RiskState:            "low",
			ContextResetRequired: false,
			ExternalClaimStatus:  "candidate_only",
		},
		FailureBreadcrumbs: []string{"do not edit main directly", "do not compare pubkey hex case-sensitively"},
		LocalEnvironmentPointers: LocalEnvironmentPointers{
			Cwd:           "repo-root",
			SeedRef:       "docs/HANDOFF-NEXT-WINDOW.md",
			ProofCommands: []string{"go test ./kernel/contract/..."},
			ExpectedFiles: []string{"kernel/contract/contract.go"},
		},
	}
	if err := valid.Validate(); err != nil {
		t.Fatalf("expected valid seed, got %v", err)
	}

	incomplete := valid
	incomplete.CurrentEntropyStateFlags = EntropyStateFlags{}
	incomplete.FailureBreadcrumbs = []string{"   "}
	incomplete.LocalEnvironmentPointers = LocalEnvironmentPointers{
		Cwd:           "repo",
		SeedRef:       "seed.json",
		ProofCommands: []string{"ok", "  "},
		ExpectedFiles: []string{"a.go"},
	}
	err := incomplete.Validate()
	if err == nil {
		t.Fatal("expected error for seed with missing/blank recovery fields")
	}
	for _, field := range []string{"current_entropy_state_flags", "failure_breadcrumbs", "local_environment_pointers"} {
		if !strings.Contains(err.Error(), field) {
			t.Fatalf("expected missing field %q in error %q", field, err.Error())
		}
	}

	emptyErr := (XYZSeedV1{}).Validate()
	if emptyErr == nil {
		t.Fatal("expected error for empty seed")
	}
	for _, field := range []string{"schema_version", "identity", "truth_boundary", "next_bounded_action", "unload_rule"} {
		if !strings.Contains(emptyErr.Error(), field) {
			t.Fatalf("expected missing field %q in error %q", field, emptyErr.Error())
		}
	}
}
