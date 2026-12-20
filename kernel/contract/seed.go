package contract

import (
	"fmt"
	"strings"
)

// SeedSchemaV1 identifies the hardened recovery seed contract distilled from
// seed-reconstruction checks. It keeps only bounded, reproducible state so a
// fresh session can recover next actions without transcript memory.
const SeedSchemaV1 = "xyz-seed-v1"

// EntropyStateFlags records explicit operational state flags on a recovery seed.
type EntropyStateFlags struct {
	TerminationReason    string `json:"termination_reason"`
	RiskState            string `json:"risk_state"`
	ContextResetRequired bool   `json:"context_reset_required"`
	ExternalClaimStatus  string `json:"external_claim_status"`
}

// LocalEnvironmentPointers anchors a seed to concrete local files and checks.
type LocalEnvironmentPointers struct {
	Cwd           string   `json:"cwd"`
	SeedRef       string   `json:"seed_ref"`
	ProofCommands []string `json:"proof_commands"`
	ExpectedFiles []string `json:"expected_files"`
}

// XYZSeedV1 is the minimum self-contained recovery seed contract.
type XYZSeedV1 struct {
	SchemaVersion            string                   `json:"schema_version"`
	Identity                 string                   `json:"identity"`
	TruthBoundary            string                   `json:"truth_boundary"`
	NextBoundedAction        string                   `json:"next_bounded_action"`
	UnloadRule               string                   `json:"unload_rule"`
	CurrentEntropyStateFlags EntropyStateFlags        `json:"current_entropy_state_flags"`
	FailureBreadcrumbs       []string                 `json:"failure_breadcrumbs"`
	LocalEnvironmentPointers LocalEnvironmentPointers `json:"local_environment_pointers"`
}

func allNonBlank(xs []string) bool {
	if len(xs) == 0 {
		return false
	}
	for _, s := range xs {
		if strings.TrimSpace(s) == "" {
			return false
		}
	}
	return true
}

// MissingFields returns all required recovery fields missing or blank on the seed.
func (s XYZSeedV1) MissingFields() []string {
	var missing []string
	if strings.TrimSpace(s.SchemaVersion) != SeedSchemaV1 {
		missing = append(missing, "schema_version")
	}
	if strings.TrimSpace(s.Identity) == "" {
		missing = append(missing, "identity")
	}
	if strings.TrimSpace(s.TruthBoundary) == "" {
		missing = append(missing, "truth_boundary")
	}
	if strings.TrimSpace(s.NextBoundedAction) == "" {
		missing = append(missing, "next_bounded_action")
	}
	if strings.TrimSpace(s.UnloadRule) == "" {
		missing = append(missing, "unload_rule")
	}
	if strings.TrimSpace(s.CurrentEntropyStateFlags.TerminationReason) == "" ||
		strings.TrimSpace(s.CurrentEntropyStateFlags.RiskState) == "" ||
		strings.TrimSpace(s.CurrentEntropyStateFlags.ExternalClaimStatus) == "" {
		missing = append(missing, "current_entropy_state_flags")
	}
	if !allNonBlank(s.FailureBreadcrumbs) {
		missing = append(missing, "failure_breadcrumbs")
	}
	if strings.TrimSpace(s.LocalEnvironmentPointers.Cwd) == "" ||
		strings.TrimSpace(s.LocalEnvironmentPointers.SeedRef) == "" ||
		!allNonBlank(s.LocalEnvironmentPointers.ProofCommands) ||
		!allNonBlank(s.LocalEnvironmentPointers.ExpectedFiles) {
		missing = append(missing, "local_environment_pointers")
	}
	return missing
}

// Validate fails closed when any required recovery field is missing or blank.
func (s XYZSeedV1) Validate() error {
	if missing := s.MissingFields(); len(missing) > 0 {
		return fmt.Errorf("xyz-seed-v1 needs_hardening: missing %s", strings.Join(missing, ", "))
	}
	return nil
}
