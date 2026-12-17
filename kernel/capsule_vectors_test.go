package kernel

import (
	"bytes"
	"compress/gzip"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// TT-09: shared inner-layer tamper vectors.
//
// The outer SHA-256 in the 40-byte header has no key: an attacker who edits the
// payload simply recomputes it. The layers that actually protect a capsule are the
// inner ones (blob hash, gzip cap, Merkle root, Ed25519 signature), so every vector
// below is *resealed* (outer SHA recomputed) and must still be rejected by its inner
// layer. The same files are consumed by verifiers/tamper_parity.py for Go, Python
// and Rust. Regenerate with:  go test ./kernel -run TestCapsuleSharedVectors -update
var updateVectors = flag.Bool("update", false, "rewrite testdata/vectors/*.cap and *.expect")

const vectorsDir = "../testdata/vectors"

// Error codes asserted by the vectors (also the contract the Python verifier follows).
const (
	vecErrBlob = "ERR_XYZ_BLOB_TAMPERED"
	vecErrRoot = "ERR_XYZ_ROOT_TAMPERED"
	vecErrBomb = "ERR_XYZ_GZIP_BOMB_LIMIT_EXCEEDED"
	vecErrSig  = "ERR_XYZ_INVALID_ED25519_SIG"
)

// resealOuter recomputes the outer SHA-256 (header bytes [8,40)) over raw[40:] so a
// payload edit is invisible to the outer layer only.
func resealOuter(raw []byte) []byte {
	out := append([]byte(nil), raw...)
	sum := sha256.Sum256(out[xyzHeaderSize:])
	copy(out[8:40], sum[:])
	return out
}

// sealCapsuleJSON gzips arbitrary inner bytes into a v2.0 file with a correct outer SHA.
func sealCapsuleJSON(t testing.TB, inner []byte) []byte {
	t.Helper()
	var gz bytes.Buffer
	gw, err := gzip.NewWriterLevel(&gz, gzip.BestSpeed)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := gw.Write(inner); err != nil {
		t.Fatal(err)
	}
	if err := gw.Close(); err != nil {
		t.Fatal(err)
	}
	raw := make([]byte, xyzHeaderSize, xyzHeaderSize+gz.Len())
	copy(raw, xyzFileMagic[:])
	raw = append(raw, gz.Bytes()...)
	return resealOuter(raw)
}

func vectorBaseCapsule(t testing.TB) PortableCapsule {
	t.Helper()
	seed := bytes.Repeat([]byte{0x7a}, ed25519.SeedSize) // fixed key => reproducible vectors
	priv := ed25519.NewKeyFromSeed(seed)
	store := NewContentBlobStore()
	base := NewBaseCoWLayer("main", store)
	base.Write("chain/genesis.txt", []byte("普朗克时期 · tamper vector fixture"))
	base.Write("a/b.txt", []byte("second blob so dedup is not trivial"))
	dir := t.TempDir()
	capObj, err := ExportSignedCoWToCapsule(filepath.Join(dir, "base.cap"), []*CoWLayer{base}, store, priv)
	if err != nil {
		t.Fatal(err)
	}
	return capObj
}

type capsuleVector struct {
	name  string
	code  string // "OK" or an ERR_ code that must appear in the rejection
	build func(t testing.TB, c PortableCapsule) []byte
}

func marshalSeal(t testing.TB, c PortableCapsule) []byte {
	t.Helper()
	b, err := json.Marshal(c)
	if err != nil {
		t.Fatal(err)
	}
	return sealCapsuleJSON(t, b)
}

func capsuleVectors() []capsuleVector {
	return []capsuleVector{
		{"good", "OK", func(t testing.TB, c PortableCapsule) []byte { return marshalSeal(t, c) }},
		{"blob-tampered", vecErrBlob, func(t testing.TB, c PortableCapsule) []byte {
			keys := make([]string, 0, len(c.Blobs))
			for h := range c.Blobs {
				keys = append(keys, h)
			}
			sort.Strings(keys) // deterministic: always the smallest hash key
			blobs := make(map[string][]byte, len(c.Blobs))
			for _, h := range keys {
				blobs[h] = append([]byte(nil), c.Blobs[h]...)
			}
			blobs[keys[0]][0] ^= 0x01 // flip 1 byte, keep its (now wrong) hash key
			c.Blobs = blobs
			return marshalSeal(t, c)
		}},
		{"root-zero", vecErrRoot, func(t testing.TB, c PortableCapsule) []byte {
			c.RootMerkleHex = strings.Repeat("0", 64)
			return marshalSeal(t, c)
		}},
		{"gzip-bomb", vecErrBomb, func(t testing.TB, c PortableCapsule) []byte {
			inner, err := json.Marshal(c)
			if err != nil {
				t.Fatal(err)
			}
			pad := bytes.Repeat([]byte{' '}, MaxDecompressedBytes+1-len(inner)) // valid JSON, 1 byte over cap
			return sealCapsuleJSON(t, append(inner, pad...))
		}},
		{"sig-tampered", vecErrSig, func(t testing.TB, c PortableCapsule) []byte {
			b := []byte(c.SigHex)
			if b[0] == '0' {
				b[0] = '1'
			} else {
				b[0] = '0'
			}
			c.SigHex = string(b)
			return marshalSeal(t, c)
		}},
	}
}

func vectorExpect(v capsuleVector) string {
	// code: what Go and Python must report (exit 1 + code on stderr; OK => exit 0).
	// rust: the Rust verifier only checks the outer layer, so it must say so and not claim more.
	return "code=" + v.code + "\nrust=outer-only\n"
}

func TestCapsuleSharedVectors(t *testing.T) {
	base := vectorBaseCapsule(t)
	vecs := capsuleVectors()
	if *updateVectors {
		if err := os.MkdirAll(vectorsDir, 0o755); err != nil {
			t.Fatal(err)
		}
		for _, v := range vecs {
			if err := os.WriteFile(filepath.Join(vectorsDir, v.name+".cap"), v.build(t, base), 0o644); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(vectorsDir, v.name+".expect"), []byte(vectorExpect(v)), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	check := func(t *testing.T, path, code string) {
		t.Helper()
		_, _, _, err := ImportAndVerifyCapsule(path)
		if code == "OK" {
			if err != nil {
				t.Fatalf("good vector must verify, got %v", err)
			}
			return
		}
		if err == nil {
			t.Fatalf("CRITICAL: resealed tampered capsule accepted (want %s)", code)
		}
		if !strings.Contains(err.Error(), code) {
			t.Fatalf("want error code %s, got %v", code, err)
		}
	}
	for _, v := range vecs {
		v := v
		t.Run(v.name, func(t *testing.T) {
			// 1. committed vector + its .expect file (what the Python/Rust legs also read)
			exp, err := os.ReadFile(filepath.Join(vectorsDir, v.name+".expect"))
			if err != nil {
				t.Fatalf("missing .expect (run with -update): %v", err)
			}
			if !strings.Contains(string(exp), "code="+v.code+"\n") || !strings.Contains(string(exp), "rust=") {
				t.Fatalf(".expect disagrees with the Go table: %q", exp)
			}
			check(t, filepath.Join(vectorsDir, v.name+".cap"), v.code)
			// 2. freshly built from the same recipe (does not depend on the committed bytes)
			fresh := filepath.Join(t.TempDir(), v.name+".cap")
			if err := os.WriteFile(fresh, v.build(t, base), 0o644); err != nil {
				t.Fatal(err)
			}
			check(t, fresh, v.code)
		})
	}
}

// resealOuter is all a keyless attacker needs: an unsealed edit trips the outer checksum,
// a resealed one sails through it (so the inner layers above are what is under test).
func TestResealOuterDefeatsOuterOnly(t *testing.T) {
	b := marshalSeal(t, vectorBaseCapsule(t))
	m := append([]byte(nil), b...)
	m[len(m)/2] ^= 1
	if _, err := verifyAndGunzipCapsule(m); err == nil || !strings.Contains(err.Error(), "ERR_XYZ_OUTER_CHECKSUM_TAMPERED") {
		t.Fatalf("unsealed edit must trip the outer checksum, got %v", err)
	}
	r := resealOuter(m)
	if bytes.Equal(r[8:40], m[8:40]) {
		t.Fatal("resealOuter did not change the header checksum")
	}
	if _, err := verifyAndGunzipCapsule(r); err != nil && strings.Contains(err.Error(), "OUTER_CHECKSUM") {
		t.Fatalf("resealed capsule must pass the outer layer, got %v", err)
	}
}
