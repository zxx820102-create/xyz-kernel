package kernel

import (
	"crypto/ed25519"
	"crypto/rand"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestDarkMatterFailClosedClosureAndHebbianStoreIntegration(t *testing.T) {
	tmp := t.TempDir()

	// 1. UnifiedUltimateStore + PredictiveHebbianMemory hot-read wiring + Private fail-closed paths
	var key [32]byte
	_, _ = rand.Read(key[:])
	storeNoKey, err := OpenUnifiedUltimateStore(filepath.Join(tmp, "nokey"), 4, nil)
	if err != nil {
		t.Fatalf("open nokey store: %v", err)
	}
	if _, err := storeNoKey.PutPrivate("secret", []byte("hi")); err == nil {
		t.Fatalf("expected ERR_PRIVATE_WRITE_REQUIRES_MASTER_KEY")
	}
	if _, err := storeNoKey.GetPrivate("secret"); err == nil {
		t.Fatalf("expected ERR_NO_MASTER_KEY")
	}
	_ = storeNoKey.Close()

	store, err := OpenUnifiedUltimateStore(filepath.Join(tmp, "withkey"), 4, &key)
	if err != nil {
		t.Fatalf("open withkey store: %v", err)
	}
	defer store.Close()
	if _, err := store.GetPrivate("missing"); err == nil {
		t.Fatalf("expected ERR_PRIVATE_KEY_NOT_FOUND")
	}
	// Nil-hebbian safety guard on GetPublic
	if _, _, ok := (&UnifiedUltimateStore{}).GetPublic("any"); ok {
		t.Fatalf("expected nil-hebbian GetPublic to return false")
	}
	// Train associative sequence A -> B -> C through UnifiedUltimateStore.GetPublic
	_, _ = store.PutPublic("wish-A", []byte("alpha"))
	_, _ = store.PutPublic("wish-B", []byte("beta"))
	_, _ = store.PutPublic("wish-C", []byte("gamma"))
	for i := 0; i < 3; i++ {
		store.GetPublic("wish-A")
		store.GetPublic("wish-B")
		store.GetPublic("wish-C")
	}
	store.hebbian.EvictHot()
	_, hotA, okA := store.GetPublic("wish-A")
	valB, hotB, okB := store.GetPublic("wish-B")
	valC, hotC, okC := store.GetPublic("wish-C")
	if !okA || hotA || !okB || !hotB || string(valB) != "beta" || !okC || !hotC || string(valC) != "gamma" {
		t.Fatalf("UnifiedUltimateStore Hebbian hot path failed: A=(%v,%v) B=(%v,%v,%q) C=(%v,%v,%q)",
			okA, hotA, okB, hotB, string(valB), okC, hotC, string(valC))
	}

	// 2. OpenShardedMmapWAL fail-closed invalid shard counts & unwritable parent path
	if _, err := OpenShardedMmapWAL(filepath.Join(tmp, "badpow"), 3); err == nil {
		t.Fatalf("expected ERR_SHARD_COUNT_MUST_BE_POW2 for 3 shards")
	}
	blockingFile := filepath.Join(tmp, "not_a_dir")
	_ = os.WriteFile(blockingFile, []byte("x"), 0o600)
	if _, err := OpenShardedMmapWAL(filepath.Join(blockingFile, "sub"), 2); err == nil {
		t.Fatalf("expected error when parent is a file")
	}

	// 3. VerifyCapsuleSignature fail-closed paths (bad pubkey, bad sig, invalid Ed25519)
	if err := VerifyCapsuleSignature(PortableCapsule{}); err != nil {
		t.Fatalf("unsigned capsule should pass: %v", err)
	}
	if err := VerifyCapsuleSignature(PortableCapsule{SignerPubHex: "zz"}); err == nil {
		t.Fatalf("expected ERR_XYZ_BAD_PUBKEY")
	}
	pub, _, _ := ed25519.GenerateKey(rand.Reader)
	pubHex := encodeHexBytes(pub)
	if err := VerifyCapsuleSignature(PortableCapsule{SignerPubHex: pubHex, SigHex: "1234"}); err == nil {
		t.Fatalf("expected ERR_XYZ_BAD_SIG")
	}
	fakeSig := make([]byte, ed25519.SignatureSize)
	if err := VerifyCapsuleSignature(PortableCapsule{SignerPubHex: pubHex, SigHex: encodeHexBytes(fakeSig), RootMerkleHex: "abcd"}); err == nil {
		t.Fatalf("expected ERR_XYZ_INVALID_ED25519_SIG")
	}

	// 4. VerifyConsentChain fail-closed paths (empty, bad pub, bad sig, invalid sig, broken parent, expiry escalation)
	now := time.Now()
	if err := VerifyConsentChain(nil, "read", now, nil); err == nil {
		t.Fatalf("expected ERR_EMPTY_CONSENT_CHAIN")
	}
	badPubCap := ConsentCapability{TokenID: "t1", NotBefore: now.Unix() - 10, ExpiresAt: now.Unix() + 60, IssuerPubHex: "bad"}
	if err := VerifyConsentChain([]ConsentCapability{badPubCap}, "read", now, nil); err == nil {
		t.Fatalf("expected ERR_BAD_ISSUER_KEY")
	}
	badSigCap := badPubCap
	badSigCap.IssuerPubHex = pubHex
	badSigCap.SigHex = "short"
	if err := VerifyConsentChain([]ConsentCapability{badSigCap}, "read", now, nil); err == nil {
		t.Fatalf("expected ERR_BAD_SIG")
	}
	invSigCap := badSigCap
	invSigCap.SigHex = encodeHexBytes(fakeSig)
	if err := VerifyConsentChain([]ConsentCapability{invSigCap}, "read", now, nil); err == nil {
		t.Fatalf("expected ERR_CONSENT_SIG_INVALID")
	}
	// Valid root + broken child parent / expiry escalation
	_, priv, _ := ed25519.GenerateKey(rand.Reader)
	rootCap, err := IssueRootConsent(priv, "agent-root", "wish", now.Add(-time.Minute), now.Add(time.Hour))
	if err != nil {
		t.Fatalf("IssueRootConsent: %v", err)
	}
	childBadParent, err := DelegateConsent(rootCap, priv, "agent-child", "wish/read", now.Add(30*time.Minute))
	if err != nil {
		t.Fatalf("DelegateConsent: %v", err)
	}
	childBadParent.ParentID = "wrong-parent"
	childBadParent.SigHex = encodeHexBytes(ed25519.Sign(priv, capabilityPayloadBytes(childBadParent)))
	if err := VerifyConsentChain([]ConsentCapability{rootCap, childBadParent}, "wish/read", now, nil); err == nil {
		t.Fatalf("expected ERR_CONSENT_CHAIN_BREAK")
	}
	// Craft forged expiry-escalated child directly
	childExpEsc := childBadParent
	childExpEsc.ParentID = rootCap.TokenID
	childExpEsc.ExpiresAt = now.Add(2 * time.Hour).Unix()
	childExpEsc.SigHex = encodeHexBytes(ed25519.Sign(priv, capabilityPayloadBytes(childExpEsc)))
	if err := VerifyConsentChain([]ConsentCapability{rootCap, childExpEsc}, "wish/read", now, nil); err == nil {
		t.Fatalf("expected ERR_CONSENT_EXPIRY_ESCALATION")
	}

	// 6. StepDurable fail-closed paths (nil/0 budget, completed, tampered code, stack underflow, non-int arith)
	if _, _, err := StepDurable(nil, 1, RuntimePolicy{}); err == nil {
		t.Fatalf("expected ERR_INVALID_DURABLE_ARGS")
	}
	cpDone := &DurableCheckpoint{Completed: true}
	if steps, paused, err := StepDurable(cpDone, 5, RuntimePolicy{}); err != nil || steps != 0 || paused {
		t.Fatalf("completed checkpoint should no-op cleanly")
	}
	cpTamper := NewDurableCheckpoint("agent", "PUSH 1\nPUSH 2\nADD")
	cpTamper.CodeSHA = "0000"
	if _, _, err := StepDurable(cpTamper, 5, RuntimePolicy{}); err == nil {
		t.Fatalf("expected ERR_CHECKPOINT_CODE_TAMPERED")
	}
	cpUnderflow := NewDurableCheckpoint("agent", "ADD")
	if _, _, err := StepDurable(cpUnderflow, 5, RuntimePolicy{}); err == nil {
		t.Fatalf("expected ERR_STACK_UNDERFLOW")
	}
	cpBadInt := NewDurableCheckpoint("agent", "PUSH abc\nPUSH 1\nADD")
	if _, _, err := StepDurable(cpBadInt, 5, RuntimePolicy{}); err == nil {
		t.Fatalf("expected ERR_NON_INTEGER_ARITH")
	}
	cpSubMul := NewDurableCheckpoint("agent", "PUSH 10\nPUSH 3\nSUB\nPUSH 2\nMUL")
	if _, _, err := StepDurable(cpSubMul, 10, RuntimePolicy{}); err != nil || len(cpSubMul.Stack) != 1 || cpSubMul.Stack[0] != "14" {
		t.Fatalf("SUB/MUL failed: err=%v stack=%v", err, cpSubMul.Stack)
	}
	// execDurableExtCall fail-closed branches (bad format, denied perm, nil executor, executor error)
	cpExtBad := NewDurableCheckpoint("agent", "EXT.CALL malformed")
	if _, _, err := StepDurable(cpExtBad, 5, RuntimePolicy{}); err == nil {
		t.Fatalf("expected ERR_BAD_EXT_CALL")
	}
	cpExtDenied := NewDurableCheckpoint("agent", "EXT.CALL net|k1|p1")
	if _, _, err := StepDurable(cpExtDenied, 5, RuntimePolicy{AllowedPerms: map[string]bool{}}); err == nil {
		t.Fatalf("expected ERR_PERMISSION_REVOKED_OR_DENIED")
	}
	cpExtNoExec := NewDurableCheckpoint("agent", "EXT.CALL net|k1|p1")
	if _, _, err := StepDurable(cpExtNoExec, 5, RuntimePolicy{AllowedPerms: map[string]bool{"net": true}}); err == nil {
		t.Fatalf("expected ERR_NO_EXT_EXECUTOR")
	}
	cpExtErr := NewDurableCheckpoint("agent", "EXT.CALL net|k1|p1")
	if _, _, err := StepDurable(cpExtErr, 5, RuntimePolicy{
		AllowedPerms: map[string]bool{"net": true},
		ExternalExec: func(p, k, d string) (string, error) { return "", os.ErrPermission },
	}); err == nil {
		t.Fatalf("expected ExternalExec error propagation")
	}

	// 7. ImportPrivateEncryptedXYZ fail-closed paths (missing file, bad magic, outer tamper)
	if _, err := ImportPrivateEncryptedXYZ(filepath.Join(tmp, "nope.xyze"), key); err == nil {
		t.Fatalf("expected read error for missing xyze")
	}
	badMagicPath := filepath.Join(tmp, "badmagic.xyze")
	_ = os.WriteFile(badMagicPath, []byte("short"), 0o600)
	if _, err := ImportPrivateEncryptedXYZ(badMagicPath, key); err == nil {
		t.Fatalf("expected ERR_XYZE_BAD_MAGIC")
	}
	tamperXYZE := make([]byte, 64)
	copy(tamperXYZE[0:8], xyzPrivateMagic[:])
	tamperPath := filepath.Join(tmp, "tamper.xyze")
	_ = os.WriteFile(tamperPath, tamperXYZE, 0o600)
	if _, err := ImportPrivateEncryptedXYZ(tamperPath, key); err == nil {
		t.Fatalf("expected ERR_XYZE_OUTER_TAMPERED")
	}

	// 8. OpenMmapIndex fail-closed on missing & truncated files
	if _, err := OpenMmapIndex(filepath.Join(tmp, "missing.midx"), true); err == nil {
		t.Fatalf("expected error opening missing midx")
	}
	badMidx := filepath.Join(tmp, "bad.midx")
	_ = os.WriteFile(badMidx, []byte("tiny"), 0o600)
	if _, err := OpenMmapIndex(badMidx, true); err == nil {
		t.Fatalf("expected error opening truncated midx")
	}
}

func encodeHexBytes(b []byte) string {
	const hextable = "0123456789abcdef"
	dst := make([]byte, len(b)*2)
	for i, v := range b {
		dst[i*2] = hextable[v>>4]
		dst[i*2+1] = hextable[v&0x0f]
	}
	return string(dst)
}
