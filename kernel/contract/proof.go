package contract

import (
	"errors"
	"fmt"
	"strings"
)

// ProofStatus enumerates the allowed states in the candidate-to-truth gate.
type ProofStatus string

const (
	ProofCandidate ProofStatus = "candidate"
	ProofVerified  ProofStatus = "verified"
	ProofRejected  ProofStatus = "rejected"
)

func isValidProofStatus(st ProofStatus) bool {
	switch st {
	case ProofCandidate, ProofVerified, ProofRejected:
		return true
	default:
		return false
	}
}

// ProofGateEntry gates promotion from external candidate text to verified local state.
type ProofGateEntry struct {
	Claim         string      `json:"claim"`
	Source        string      `json:"source"`
	Status        ProofStatus `json:"status"`
	ProofCmd      string      `json:"proof_cmd,omitempty"`
	ExitCode      int         `json:"exit_code"`
	ReceiptSHA256 string      `json:"receipt_sha256,omitempty"`
}

// ValidatePromotion enforces that external/candidate entries cannot be marked
// verified without a reproducible command, exit code 0, and a 64-char hex receipt.
func (e ProofGateEntry) ValidatePromotion() error {
	if strings.TrimSpace(e.Claim) == "" {
		return errors.New("proof gate: empty claim")
	}
	if strings.TrimSpace(e.Source) == "" {
		return errors.New("proof gate: empty source")
	}
	switch e.Status {
	case ProofCandidate, ProofRejected:
		return nil
	case ProofVerified:
		if strings.TrimSpace(e.ProofCmd) == "" {
			return errors.New("proof gate: verified requires non-empty proof_cmd")
		}
		if e.ExitCode != 0 {
			return fmt.Errorf("proof gate: verified requires exit_code 0, got %d", e.ExitCode)
		}
		if !IsLowerHex64(e.ReceiptSHA256) {
			return errors.New("proof gate: verified requires lowercase 64-char hex receipt_sha256")
		}
		return nil
	default:
		return fmt.Errorf("proof gate: invalid status %q", e.Status)
	}
}

// ClaimClass classifies statements in an evidence ledger to keep metaphor and
// unsupported speculation separate from verified local engineering facts.
type ClaimClass string

const (
	ClaimFact             ClaimClass = "fact"
	ClaimProtocol         ClaimClass = "protocol"
	ClaimHypothesis       ClaimClass = "hypothesis"
	ClaimMetaphor         ClaimClass = "metaphor"
	ClaimRisk             ClaimClass = "risk"
	ClaimUnsupportedClaim ClaimClass = "unsupported_claim"
)

// EvidenceClaim records one classified claim with explicit uncertainty and bounds.
type EvidenceClaim struct {
	ClaimClass       ClaimClass  `json:"claim_class"`
	Statement        string      `json:"statement"`
	Status           ProofStatus `json:"status"`
	Uncertainty      string      `json:"uncertainty"`
	Counterarguments []string    `json:"counterarguments"`
	DoNotClaimYet    []string    `json:"do_not_claim_yet"`
}

// Validate enforces claim taxonomy rules, valid proof status, and blocks
// metaphors or unsupported claims from ever entering verified status.
func (c EvidenceClaim) Validate() error {
	if strings.TrimSpace(c.Statement) == "" {
		return errors.New("evidence ledger: empty statement")
	}
	if !isValidProofStatus(c.Status) {
		return fmt.Errorf("evidence ledger: invalid status %q", c.Status)
	}
	switch c.ClaimClass {
	case ClaimFact, ClaimProtocol, ClaimHypothesis, ClaimRisk:
		return nil
	case ClaimMetaphor, ClaimUnsupportedClaim:
		if c.Status == ProofVerified {
			return fmt.Errorf("evidence ledger: %s cannot be marked verified", c.ClaimClass)
		}
		return nil
	default:
		return fmt.Errorf("evidence ledger: invalid claim_class %q", c.ClaimClass)
	}
}
