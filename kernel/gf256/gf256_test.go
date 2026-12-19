package gf256

import (
	"bytes"
	"testing"
)

func TestEncodeDecodeBurstLossAndErrors(t *testing.T) {
	payload := []byte("xyz-kernel zero-dependency GF(2^8) Cauchy Reed-Solomon erasure coding test payload!")
	shards, origLen, err := Encode(payload, 4, 3)
	if err != nil || origLen != len(payload) || len(shards) != 7 {
		t.Fatalf("Encode: len=%d orig=%d err=%v", len(shards), origLen, err)
	}
	// Drop first 3 data shards consecutively (burst loss).
	surv := map[int][]byte{3: shards[3], 4: shards[4], 5: shards[5], 6: shards[6]}
	got, err := Decode(surv, 4, 3, origLen)
	if err != nil || !bytes.Equal(got, payload) {
		t.Fatalf("Decode burst loss failed: err=%v match=%v", err, bytes.Equal(got, payload))
	}
	// Empty payload edge case.
	emptyShards, emptyLen, err := Encode(nil, 2, 1)
	if err != nil || emptyLen != 0 || len(emptyShards) != 3 {
		t.Fatalf("Encode empty: %v", err)
	}
	if _, err := Decode(map[int][]byte{0: emptyShards[0], 2: emptyShards[2]}, 2, 1, 0); err != nil {
		t.Fatalf("Decode empty: %v", err)
	}
	// Error paths.
	if _, _, err := Encode(payload, 0, 2); err == nil {
		t.Fatal("expected ERR_BAD_RS_PARAMS")
	}
	if _, err := Decode(map[int][]byte{0: shards[0]}, 4, 3, origLen); err == nil {
		t.Fatal("expected ERR_RS_INSUFFICIENT_SHARDS")
	}
	if _, err := Decode(surv, 4, 3, origLen+999); err == nil {
		t.Fatal("expected ERR_RS_ORIG_LEN")
	}
	if _, err := invertMatrix([][]byte{{0, 0}, {0, 0}}); err == nil {
		t.Fatal("expected ERR_SINGULAR_MATRIX")
	}
}
