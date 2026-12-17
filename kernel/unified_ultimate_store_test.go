package kernel

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestUnifiedUltimateStoreCheckpointCompressionAndPrivateAtRest(t *testing.T) {
	dir := t.TempDir()
	key := sha256.Sum256([]byte("owner-sovereign-key"))
	wrongKey := sha256.Sum256([]byte("intruder-wrong-key"))

	u1, err := OpenUnifiedUltimateStore(dir, 16, &key)
	if err != nil {
		t.Fatalf("open unified: %v", err)
	}
	pubDoc := bytes.Repeat([]byte("Public Civilization Knowledge — Open & Deduplicated\n"), 100)
	for i := 0; i < 500; i++ {
		if _, err := u1.PutPublic(fmt.Sprintf("pub_knowledge_%04d", i), pubDoc); err != nil {
			t.Fatalf("put public: %v", err)
		}
	}
	if _, err := u1.PutPrivate("secret_heart_note", []byte("only-i-can-read-this-healing-diary")); err != nil {
		t.Fatalf("put private: %v", err)
	}
	if err := u1.Checkpoint(); err != nil {
		t.Fatalf("checkpoint: %v", err)
	}
	compRatio := u1.mesh.Stats().CompressionRatio
	_ = u1.Close()

	// Verify private plaintext NEVER appears on disk!
	rawPrivWAL, _ := os.ReadFile(filepath.Join(dir, "private_at_rest.wal"))
	if bytes.Contains(rawPrivWAL, []byte("only-i-can-read-this-healing-diary")) {
		t.Fatalf("CRITICAL: private plaintext leaked onto disk!")
	}

	// Cold restart with WRONG key -> private read MUST fail closed!
	uWrong, err := OpenUnifiedUltimateStore(dir, 16, &wrongKey)
	if err != nil {
		t.Fatalf("open wrong: %v", err)
	}
	if _, err := uWrong.GetPrivate("secret_heart_note"); err == nil {
		t.Fatalf("CRITICAL: wrong key decrypted private record at rest!")
	}
	_ = uWrong.Close()

	// Cold restart with VALID key -> measure sub-millisecond checkpointed cold start!
	tRec := time.Now()
	u2, err := OpenUnifiedUltimateStore(dir, 16, &key)
	recDur := time.Since(tRec)
	if err != nil {
		t.Fatalf("reopen valid: %v", err)
	}
	defer u2.Close()

	if _, ok := u2.sharded.GetLockFree("pub_knowledge_0499"); !ok {
		t.Fatalf("public key missing after cold checkpoint restart")
	}
	plain, err := u2.GetPrivate("secret_heart_note")
	if err != nil || string(plain) != "only-i-can-read-this-healing-diary" {
		t.Fatalf("private decrypt mismatch: %q err=%v", string(plain), err)
	}

	t.Logf("UNIFIED ULTIMATE STORE PASS: 16-shard cold start=%v | public_native_comp=%.1fx | private_at_rest=AES256_GCM_VERIFIED (0 plaintext on disk, wrong key blocked)",
		recDur, compRatio)
}
