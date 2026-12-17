package kernel

import (
	"crypto/ed25519"
	"crypto/rand"
	"testing"
	"time"
)

func TestSovereignConsentAttenuationAndCascadingRevocation(t *testing.T) {
	_, humanPriv, _ := ed25519.GenerateKey(rand.Reader)
	_, agentAPriv, _ := ed25519.GenerateKey(rand.Reader)

	now := time.Date(2026, 12, 15, 1, 5, 0, 0, time.UTC)

	// 1. Human grants Agent A consent for "memory/health" for 24h
	rootCap, err := IssueRootConsent(humanPriv, "agent-A", "memory/health", now.Add(-time.Minute), now.Add(24*time.Hour))
	if err != nil {
		t.Fatalf("issue root: %v", err)
	}

	// 2. Agent A attempts to ESCALATE scope to "memory/finance" -> MUST be blocked!
	if _, err := DelegateConsent(rootCap, agentAPriv, "agent-B", "memory/finance", now.Add(1*time.Hour)); err == nil {
		t.Fatalf("CRITICAL: scope escalation was NOT blocked!")
	}
	// Agent A attempts to ESCALATE expiry beyond parent -> MUST be blocked!
	if _, err := DelegateConsent(rootCap, agentAPriv, "agent-B", "memory/health/read", now.Add(48*time.Hour)); err == nil {
		t.Fatalf("CRITICAL: expiry escalation was NOT blocked!")
	}

	// 3. Agent A validly attenuates scope to "memory/health/read" for 1h for Agent B
	childCap, err := DelegateConsent(rootCap, agentAPriv, "agent-B", "memory/health/read", now.Add(1*time.Hour))
	if err != nil {
		t.Fatalf("valid delegate failed: %v", err)
	}

	chain := []ConsentCapability{rootCap, childCap}
	if err := VerifyConsentChain(chain, "memory/health/read", now, nil); err != nil {
		t.Fatalf("valid chain rejected: %v", err)
	}
	// Agent B cannot write with a read-only attenuated token
	if err := VerifyConsentChain(chain, "memory/health/write", now, nil); err == nil {
		t.Fatalf("CRITICAL: write allowed with read-only consent!")
	}

	// 4. INSTANT CASCADING REVOCATION: Human revokes rootCap -> Agent B's childCap dies IMMEDIATELY!
	revoked := map[string]bool{rootCap.TokenID: true}
	if err := VerifyConsentChain(chain, "memory/health/read", now, revoked); err == nil {
		t.Fatalf("CRITICAL: child capability survived parent revocation!")
	}

	t.Logf("SOVEREIGN CONSENT PASS: root(%s) -> attenuated_child(%s) | escalation=BLOCKED | cascading_revocation=INSTANT_KILL",
		rootCap.TokenID[:10], childCap.TokenID[:10])
}
