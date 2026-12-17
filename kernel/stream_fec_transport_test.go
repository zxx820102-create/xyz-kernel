package kernel

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestMultiBlockStreaming0RTTFECOverFullXYZCapsuleUnder25PercentLoss(t *testing.T) {
	// 1. Pack this ENTIRE directory into a real >100KB universal .xyz v2.0 capsule!
	dir := t.TempDir()
	srcXYZ := filepath.Join(dir, "full_kernel.xyz")
	capObj, err := PackDirectoryToCapsule(".", srcXYZ, "main", "mac-host")
	if err != nil {
		t.Fatalf("pack full kernel: %v", err)
	}
	rawXYZ, err := os.ReadFile(srcXYZ)
	if err != nil {
		t.Fatalf("read packed .xyz: %v", err)
	}

	// 2. Negotiate a true X25519 Perfect Forward Secret session key (RFC 7748 + HKDF-SHA256)
	alice, err := NewEphemeralHandshake()
	if err != nil {
		t.Fatalf("alice pfs: %v", err)
	}
	bob, err := NewEphemeralHandshake()
	if err != nil {
		t.Fatalf("bob pfs: %v", err)
	}
	keyA, err := alice.DeriveForwardSecretKey(bob.Pub, []byte("xyz-psk"))
	if err != nil {
		t.Fatalf("derive A: %v", err)
	}
	keyB, err := bob.DeriveForwardSecretKey(alice.Pub, []byte("xyz-psk"))
	if err != nil || keyA != keyB {
		t.Fatalf("derive B mismatch: %v", err)
	}

	// Stream-encode the full .xyz capsule using TRUE GF(256) Cauchy Reed-Solomon MDS!
	tEnc := time.Now()
	pkts, nGroups, err := EncodeFECStream(keyA, rawXYZ, StreamFECChunkSize, 8, 0.25)
	encDur := time.Since(tEnc)
	if err != nil || nGroups < 3 {
		t.Fatalf("encode stream: groups=%d err=%v", nGroups, err)
	}

	// 3. Brutally drop FOUR CONSECUTIVE data shards (0, 1, 2, 3) in EVERY SINGLE group (30%+ burst loss!)
	//    Old striped XOR would FAIL here; true GF(256) MDS Reed-Solomon MUST recover 100%!
	var surviving []XYZPacket
	dropped := 0
	for _, pkt := range pkts {
		if pkt.ShardIdx <= 3 {
			dropped++
			continue
		}
		surviving = append(surviving, pkt)
	}

	// 4. Reconstruct the ENTIRE .xyz file in 0 RTT using Bob's PFS key without a single retransmission!
	tDec := time.Now()
	rebuilt, recShards, err := DecodeFECStream(keyB, surviving, nGroups)
	decDur := time.Since(tDec)
	if err != nil || recShards != dropped || !bytes.Equal(rebuilt, rawXYZ) {
		t.Fatalf("stream decode failed: rec=%d/%d equal=%v err=%v", recShards, dropped, bytes.Equal(rebuilt, rawXYZ), err)
	}

	// 5. Write reconstructed .xyz to disk and cryptographically verify its RFC-9162 Merkle root!
	dstXYZ := filepath.Join(dir, "reconstructed_on_vps.xyz")
	if err := os.WriteFile(dstXYZ, rebuilt, 0o644); err != nil {
		t.Fatalf("write rebuilt: %v", err)
	}
	verified, _, _, err := ImportAndVerifyCapsule(dstXYZ)
	if err != nil || verified.RootMerkleHex != capObj.RootMerkleHex {
		t.Fatalf("reconstructed .xyz verify failed: err=%v", err)
	}

	t.Logf("FULL KERNEL .XYZ STREAMING 0-RTT FEC: file=%dB (%d groups) | dropped=%d/%d packets -> 100%% bit-exact recovered in %v (encode=%v, 0 retransmissions) | root=%s (VERIFIED!)",
		len(rawXYZ), nGroups, dropped, len(pkts), decDur, encDur, verified.RootMerkleHex[:16])
}
