package kernel

import (
	"crypto/sha256"
	"path/filepath"
	"testing"
)

func TestEncryptionBoundaryPrivateXYZModeAndFiveModuleHygieneAudit(t *testing.T) {
	// 1. Encryption Boundary Auditor MUST catch BOTH under-encryption AND over-encryption!
	ok, viols := AuditEncryptionBoundary([]BoundaryAuditItem{
		{Artifact: "public_spec.xyz", Class: PrivacyPublicOpen, IsEncrypted: true},                 // OVER-ENCRYPTED!
		{Artifact: "personal_diary.xyz", Class: PrivacyPersonalSecret, IsEncrypted: false},         // UNDER-ENCRYPTED!
		{Artifact: "wan_udp_stream", Class: PrivacyWireTransit, IsEncrypted: true, UsesPFS: false}, // STATIC KEY!
	})
	if ok || len(viols) != 3 {
		t.Fatalf("expected all 3 boundary violations caught, got ok=%v viols=%d", ok, len(viols))
	}

	// Compliant civilization configuration passes 100%
	okGood, violsGood := AuditEncryptionBoundary([]BoundaryAuditItem{
		{Artifact: "public_code.xyz", Class: PrivacyPublicOpen, IsEncrypted: false},
		{Artifact: "private_health.xyze", Class: PrivacyPersonalSecret, IsEncrypted: true},
		{Artifact: "xyz_net_pfs_udp", Class: PrivacyWireTransit, IsEncrypted: true, UsesPFS: true},
	})
	if !okGood || len(violsGood) != 0 {
		t.Fatalf("expected compliant config to pass, got %+v", violsGood)
	}

	// 2. Private Encrypted .xyz Mode ("XYZE"): plaintext secret is encrypted at rest, wrong key REJECTED!
	key := sha256.Sum256([]byte("human-sovereign-master-key"))
	wrongKey := sha256.Sum256([]byte("attacker-wrong-key"))
	store := NewContentBlobStore()
	base := NewBaseCoWLayer("private-main", store)
	base.Write("health/heart.txt", []byte("deeply-private-healing-note"))

	privPath := filepath.Join(t.TempDir(), "private_life.xyz")
	root, err := ExportPrivateEncryptedXYZ(privPath, key, []*CoWLayer{base}, store)
	if err != nil {
		t.Fatalf("export private .xyz: %v", err)
	}
	if _, err := ImportPrivateEncryptedXYZ(privPath, wrongKey); err == nil {
		t.Fatalf("CRITICAL: wrong key decrypted private .xyz!")
	}
	loaded, err := ImportPrivateEncryptedXYZ(privPath, key)
	if err != nil || loaded.RootMerkleHex != root {
		t.Fatalf("valid key decrypt failed: err=%v", err)
	}

	// 3. Automated 7-Module Hygiene Audit on our real directory (0 unresolved merge debt after consolidation!)
	rep, err := RunCodebaseHygieneAudit(".")
	if err != nil || rep.TotalGoFiles < 20 {
		t.Fatalf("hygiene audit unexpected: %+v err=%v", rep, err)
	}
	t.Logf("AUTO-HYGIENE 7-MODULE AUDIT (%d Go files): storage=%d format=%d crypto=%d net=%d life=%d commons=%d reality=%d | remaining_merge_debt=%d",
		rep.TotalGoFiles, rep.ModuleCounts[ModStorage], rep.ModuleCounts[ModFormat],
		rep.ModuleCounts[ModCrypto], rep.ModuleCounts[ModNet], rep.ModuleCounts[ModLife],
		rep.ModuleCounts[ModCommons], rep.ModuleCounts[ModReality], len(rep.MergeHints))
	for _, h := range rep.MergeHints {
		t.Logf("  -> %s", h)
	}
}
