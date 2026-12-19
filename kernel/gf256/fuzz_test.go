package gf256

import (
	"bytes"
	"testing"
)

func TestDecodeBoundaryGuards(t *testing.T) {
	if _, err := Decode(map[int][]byte{0: {1}}, 0, 1, 1); err == nil {
		t.Fatal("expected error for k=0")
	}
	if _, err := Decode(map[int][]byte{0: {1}}, 1, 1, -1); err == nil {
		t.Fatal("expected error for negative origLen")
	}
	if _, err := Decode(map[int][]byte{0: {1, 2}, 1: {3}}, 2, 1, 2); err == nil {
		t.Fatal("expected error for mismatched shard lengths")
	}
	if _, err := Decode(map[int][]byte{99: {1}, 100: {2}}, 2, 1, 2); err == nil {
		t.Fatal("expected error when shard indices are out of range")
	}
}

func FuzzEncodeDecode(f *testing.F) {
	f.Add([]byte("xyz-sovereign-seed"), uint8(2), uint8(1), uint8(0))
	f.Add([]byte(""), uint8(3), uint8(2), uint8(1))
	f.Add([]byte{0, 255, 1, 128, 42}, uint8(4), uint8(3), uint8(2))
	f.Fuzz(func(t *testing.T, data []byte, kRaw, rRaw, dropRaw uint8) {
		k := int(kRaw%6) + 1
		r := int(rRaw%4) + 1
		shards, origLen, err := Encode(data, k, r)
		if err != nil {
			t.Fatalf("Encode(%d, %d): %v", k, r, err)
		}
		// Pick k surviving shards rotated by dropRaw.
		surviving := make(map[int][]byte, k)
		n := k + r
		start := int(dropRaw) % n
		for i := 0; i < k; i++ {
			idx := (start + i) % n
			surviving[idx] = shards[idx]
		}
		got, err := Decode(surviving, k, r, origLen)
		if err != nil {
			t.Fatalf("Decode(%d, %d): %v", k, r, err)
		}
		if !bytes.Equal(got, data) {
			t.Fatalf("roundtrip mismatch: got %x want %x", got, data)
		}
	})
}
