package kernel

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"testing"
	"time"
)

func TestCivilizationNervousSystemEndToEndSpiral(t *testing.T) {
	var masterKey [32]byte
	_, _ = rand.Read(masterKey[:])

	ns, err := BootCivilizationNervousSystem(t.TempDir(), EnvBalancedMac, &masterKey)
	if err != nil {
		t.Fatalf("BootCivilizationNervousSystem failed: %v", err)
	}
	defer ns.Close()

	// 1. Issue real UCAN Consent Chain + Ephemeral X25519 Peer Key
	rootPub, rootPriv, _ := ed25519.GenerateKey(rand.Reader)
	workerPub, _, _ := ed25519.GenerateKey(rand.Reader)
	now := time.Now()
	// VerifyConsentChainFrom wants every audience to be a hex Ed25519 key (the next link's issuer).
	rootCap, err := IssueRootConsent(rootPriv, hex.EncodeToString(rootPub), "wish", now.Add(-time.Minute), now.Add(time.Hour))
	if err != nil {
		t.Fatalf("IssueRootConsent: %v", err)
	}
	childCap, err := DelegateConsent(rootCap, rootPriv, hex.EncodeToString(workerPub), "wish/heal", now.Add(30*time.Minute))
	if err != nil {
		t.Fatalf("DelegateConsent: %v", err)
	}
	peerHS, err := NewEphemeralHandshake()
	if err != nil {
		t.Fatalf("NewEphemeralHandshake: %v", err)
	}

	// 2. Process real end-to-end request through ALL 6 organs (Consent -> PFS -> P2C -> Immune -> Store -> JEPA)
	rcpt, err := ns.ProcessLiveRequest([]ConsentCapability{rootCap, childCap}, rootPub, "wish/heal", peerHS.Pub, "wish-001", []byte("heal-earth"), now)
	if err != nil {
		t.Fatalf("ProcessLiveRequest failed: %v", err)
	}
	if rcpt.ActiveVersion != "v1-genesis" || rcpt.SessionKeyFP == "" || rcpt.StoredSHA256 == "" {
		t.Fatalf("incomplete nervous receipt: %+v", rcpt)
	}

	// 3. Cascading Revocation MUST block subsequent request immediately fail-closed!
	ns.RevokedIDs[rootCap.TokenID] = true
	if _, err := ns.ProcessLiveRequest([]ConsentCapability{rootCap, childCap}, rootPub, "wish/heal", peerHS.Pub, "wish-002", []byte("blocked"), now); err == nil {
		t.Fatalf("expected revoked consent chain to be blocked fail-closed")
	}
	delete(ns.RevokedIDs, rootCap.TokenID)

	// 3b. A stranger's self-signed chain (valid signatures, wrong root) MUST be refused: the gate pins the trusted root.
	strangerPub, strangerPriv, _ := ed25519.GenerateKey(rand.Reader)
	strangerRoot, _ := IssueRootConsent(strangerPriv, hex.EncodeToString(strangerPub), "wish", now.Add(-time.Minute), now.Add(time.Hour))
	if _, err := ns.ProcessLiveRequest([]ConsentCapability{strangerRoot}, rootPub, "wish/heal", peerHS.Pub, "wish-evil", []byte("x"), now); err == nil {
		t.Fatalf("expected untrusted root to be refused")
	}

	// 4. Positive Recursive Elitist DNA Evolution Spiral (Gen 0 -> Gen 5)
	gen0Fit, finalFit, err := ns.EvolveElitistSpiral(5, 8, 20261215)
	if err != nil {
		t.Fatalf("EvolveElitistSpiral failed: %v", err)
	}
	if finalFit <= gen0Fit {
		t.Fatalf("expected elitist DNA recombination to strictly improve fitness: gen0=%.4f final=%.4f", gen0Fit, finalFit)
	}

	// 5. Next live request immediately runs on the newly evolved champion genome!
	rcptAfter, err := ns.ProcessLiveRequest([]ConsentCapability{rootCap, childCap}, rootPub, "wish/heal", peerHS.Pub, "wish-003", []byte("evolved-heal"), now)
	if err != nil {
		t.Fatalf("post-evolution ProcessLiveRequest failed: %v", err)
	}
	if rcptAfter.ActiveFitness <= rcpt.ActiveFitness {
		t.Fatalf("expected live active fitness to climb after evolution: before=%.2f after=%.2f", rcpt.ActiveFitness, rcptAfter.ActiveFitness)
	}

	// 6. Unified 13-Organ Self-Audit (LimitCone + EncryptionHygiene + MutantKill + RealityBridge)
	audit, err := ns.SelfAuditOrganism(now)
	if err != nil || !audit.Healthy || audit.MutantKillRate != 1.0 || audit.RealityObsID == "" {
		t.Fatalf("SelfAuditOrganism failed: err=%v audit=%+v", err, audit)
	}

	t.Logf("CIVILIZATION NERVOUS SYSTEM CLOSED LOOP: E2E=%.0fus (node=%d pfs=%s sha=%s) | Elitist DNA Spiral Gen0->Gen5: %.2f -> %.2f (+%.2f) | Lineage=%d | SelfAudit(Enc=%v Mutant=%.0f%% Obs=%s)",
		rcpt.ElapsedUS, rcpt.RoutedNodeID, rcpt.SessionKeyFP, rcpt.StoredSHA256,
		gen0Fit, finalFit, finalFit-gen0Fit, len(ns.Lineage), audit.EncryptionBoundary, audit.MutantKillRate*100, audit.RealityObsID)
}
