package contract

import (
	"strings"
	"testing"
)

func TestProofGateEntryPromotion(t *testing.T) {
	validReceipt := strings.Repeat("a", 64)

	candidate := ProofGateEntry{
		Claim:  "candidate insight from notebook",
		Source: "notebooklm",
		Status: ProofCandidate,
	}
	if err := candidate.ValidatePromotion(); err != nil {
		t.Fatalf("candidate should be allowed without proof: %v", err)
	}

	for _, invalid := range []ProofGateEntry{
		{Source: "s", Status: ProofCandidate},
		{Claim: "c", Status: ProofCandidate},
		{Claim: "c", Source: "s", Status: ProofStatus("unknown")},
		{Claim: "c", Source: "s", Status: ProofVerified, ExitCode: 0, ReceiptSHA256: validReceipt},
	} {
		if err := invalid.ValidatePromotion(); err == nil {
			t.Fatalf("expected validation error for %+v", invalid)
		}
	}

	bad := ProofGateEntry{
		Claim:         "unproven claim",
		Source:        "external-model",
		Status:        ProofVerified,
		ProofCmd:      "go test ./...",
		ExitCode:      1,
		ReceiptSHA256: validReceipt,
	}
	if err := bad.ValidatePromotion(); err == nil {
		t.Fatal("expected error when exit_code != 0")
	}

	bad.ExitCode = 0
	bad.ReceiptSHA256 = strings.Repeat("A", 64)
	if err := bad.ValidatePromotion(); err == nil {
		t.Fatal("expected error when receipt_sha256 is uppercase")
	}

	bad.ReceiptSHA256 = validReceipt
	if err := bad.ValidatePromotion(); err != nil {
		t.Fatalf("expected valid verified entry, got %v", err)
	}
}

func TestEvidenceClaimTaxonomy(t *testing.T) {
	if err := (EvidenceClaim{ClaimClass: ClaimFact, Statement: "verified local fact", Status: ProofVerified}).Validate(); err != nil {
		t.Fatalf("fact should be allowed: %v", err)
	}
	if err := (EvidenceClaim{ClaimClass: ClaimFact, Statement: "   ", Status: ProofCandidate}).Validate(); err == nil {
		t.Fatal("expected error for empty statement")
	}
	if err := (EvidenceClaim{ClaimClass: ClaimFact, Statement: "bad status", Status: ProofStatus("bogus")}).Validate(); err == nil {
		t.Fatal("expected error for invalid status on fact")
	}

	metaphorCandidate := EvidenceClaim{
		ClaimClass: ClaimMetaphor,
		Statement:  "breathing cycle analogy for expansion and contraction",
		Status:     ProofCandidate,
	}
	if err := metaphorCandidate.Validate(); err != nil {
		t.Fatalf("metaphor as candidate should be allowed: %v", err)
	}

	metaphorVerified := metaphorCandidate
	metaphorVerified.Status = ProofVerified
	if err := metaphorVerified.Validate(); err == nil {
		t.Fatal("metaphor must not be marked verified")
	}

	unsupportedVerified := EvidenceClaim{
		ClaimClass: ClaimUnsupportedClaim,
		Statement:  "software possesses subjective consciousness",
		Status:     ProofVerified,
	}
	if err := unsupportedVerified.Validate(); err == nil {
		t.Fatal("unsupported_claim must not be marked verified")
	}

	invalidClass := EvidenceClaim{
		ClaimClass: ClaimClass("cosmic_truth"),
		Statement:  "invalid label",
		Status:     ProofCandidate,
	}
	if err := invalidClass.Validate(); err == nil {
		t.Fatal("expected error for invalid claim_class")
	}
}
