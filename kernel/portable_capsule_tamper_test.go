package kernel

import (
	"crypto/ed25519"
	"crypto/rand"
	"os"
	"path/filepath"
	"testing"
)

// TestXYZv2OneBitFlipRejectedEverywhere is the Go leg of the A2 negative parity suite
// (the Python/Rust legs run via verifiers/tamper_parity.py in `make verify-all`).
// Flipping ANY single bit in the 40-byte header, and a spread of payload/tail positions
// of a SIGNED capsule, plus every truncation below the header, must be rejected.
func TestXYZv2OneBitFlipRejectedEverywhere(t *testing.T) {
	dir := t.TempDir()
	good := filepath.Join(dir, "good.xyz")
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	store := NewContentBlobStore()
	base := NewBaseCoWLayer("main", store)
	base.Write("a/b.txt", []byte("one-bit tamper parity fixture"))
	if _, err := ExportSignedCoWToCapsule(good, []*CoWLayer{base}, store, priv); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := ImportAndVerifyCapsule(good); err != nil {
		t.Fatalf("baseline must verify: %v", err)
	}
	raw, err := os.ReadFile(good)
	if err != nil {
		t.Fatal(err)
	}

	bad := filepath.Join(dir, "bad.xyz")
	reject := func(name string, data []byte) {
		t.Helper()
		if err := os.WriteFile(bad, data, 0o644); err != nil {
			t.Fatal(err)
		}
		if _, _, _, err := ImportAndVerifyCapsule(bad); err == nil {
			t.Fatalf("CRITICAL: tampered capsule accepted: %s", name)
		}
	}

	for bit := 0; bit < xyzHeaderSize*8; bit++ { // every header bit (magic + outer SHA-256)
		m := append([]byte(nil), raw...)
		m[bit/8] ^= 1 << (bit % 8)
		reject("header-bit", m)
	}
	n := len(raw)
	for _, idx := range []int{xyzHeaderSize, xyzHeaderSize + (n-xyzHeaderSize)/2, n - 8, n - 4, n - 1} {
		for bit := 0; bit < 8; bit++ { // payload start/middle, gzip CRC/ISIZE, very last byte
			m := append([]byte(nil), raw...)
			m[idx] ^= 1 << bit
			reject("payload/tail-bit", m)
		}
	}
	for _, cut := range []int{0, 1, 8, 39, xyzHeaderSize, n - 1} {
		reject("truncated", raw[:cut])
	}
}
