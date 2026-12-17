package kernel

import (
	"bytes"
	"testing"
	"time"
)

func TestX25519ForwardSecrecyAntiReplayAndTrueGF256ReedSolomonBurstLoss(t *testing.T) {
	// 1. X25519 Ephemeral Perfect Forward Secrecy Handshake (two independent peers)
	alice, err := NewEphemeralHandshake()
	if err != nil {
		t.Fatalf("alice keygen: %v", err)
	}
	bob, err := NewEphemeralHandshake()
	if err != nil {
		t.Fatalf("bob keygen: %v", err)
	}
	psk := []byte("optional-pq-hybrid-preshared-secret")
	kA, err := alice.DeriveForwardSecretKey(bob.Pub, psk)
	if err != nil {
		t.Fatalf("alice ecdh: %v", err)
	}
	kB, err := bob.DeriveForwardSecretKey(alice.Pub, psk)
	if err != nil {
		t.Fatalf("bob ecdh: %v", err)
	}
	if kA != kB {
		t.Fatalf("CRITICAL: X25519 derived keys diverged!")
	}
	// A second fresh session MUST derive a completely different key (Forward Secrecy!)
	alice2, _ := NewEphemeralHandshake()
	kA2, _ := alice2.DeriveForwardSecretKey(bob.Pub, psk)
	if kA2 == kA {
		t.Fatalf("CRITICAL: forward secrecy broken (identical session key)!")
	}

	// 2. 64-bit Anti-Replay Sliding Window
	var win AntiReplayWindow
	if !win.CheckAndAccept(1) || !win.CheckAndAccept(5) || !win.CheckAndAccept(3) {
		t.Fatalf("valid out-of-order packets rejected")
	}
	if win.CheckAndAccept(3) || win.CheckAndAccept(5) {
		t.Fatalf("CRITICAL: replay attack was NOT blocked!")
	}
	if !win.CheckAndAccept(100) || win.CheckAndAccept(10) {
		t.Fatalf("sliding window boundary failed")
	}

	// 3. True GF(256) Cauchy Reed-Solomon MDS Erasure Coding under CONSECUTIVE BURST LOSS!
	//    K=8 data shards + R=4 parity shards = 12 total.
	//    Destroy ALL FOUR consecutive shards 0, 1, 2, 3 (33.3% consecutive burst destruction —
	//    striped XOR would FAIL here; true GF(256) MDS Reed-Solomon MUST recover 100%!)
	payload := bytes.Repeat([]byte("TRUE-GF256-REED-SOLOMON-DEEP-SPACE-MDS-CODING!"), 300) // ~13.8KB
	tEnc := time.Now()
	shards, origLen, err := RSEncodeGF256(payload, 8, 4)
	encDur := time.Since(tEnc)
	if err != nil {
		t.Fatalf("rs encode: %v", err)
	}
	surviving := make(map[int][]byte)
	for i := 4; i < 12; i++ { // drop 0, 1, 2, 3 consecutively!
		surviving[i] = shards[i]
	}
	tDec := time.Now()
	recovered, err := RSDecodeGF256(surviving, 8, 4, origLen)
	decDur := time.Since(tDec)
	if err != nil || !bytes.Equal(recovered, payload) {
		t.Fatalf("CRITICAL: GF(256) RS failed on 4-shard consecutive burst loss: err=%v", err)
	}

	t.Logf("CIVILIZATION-GRADE CRYPTO+FEC PASS: X25519 PFS=OK | AntiReplay=BLOCKED | GF(256) RS MDS (13.8KB, 4/12=33.3%% consecutive burst loss) encode=%v decode=%v (100%% recovered!)",
		encDur, decDur)
}
