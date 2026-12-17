package kernel

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// PrivacyClass enforces the Golden Encryption Boundary across the entire XYZ civilization OS:
//   - PrivacyPublicOpen: MUST NOT be encrypted (preserves global CAS dedup, speed, transparency).
//   - PrivacyPersonalSecret: MUST be encrypted with AES-256-GCM + shreddable key.
//   - PrivacyWireTransit: MUST use X25519 Ephemeral Perfect Forward Secrecy.
type PrivacyClass string

const (
	PrivacyPublicOpen     PrivacyClass = "public_open"
	PrivacyPersonalSecret PrivacyClass = "personal_secret"
	PrivacyWireTransit    PrivacyClass = "wire_transit"
)

// BoundaryAuditItem checks whether a concrete system artifact obeys the Golden Encryption Boundary.
type BoundaryAuditItem struct {
	Artifact    string       `json:"artifact"`
	Class       PrivacyClass `json:"class"`
	IsEncrypted bool         `json:"is_encrypted"`
	UsesPFS     bool         `json:"uses_pfs"`
	Compliant   bool         `json:"compliant"`
	Reason      string       `json:"reason"`
}

// AuditEncryptionBoundary automatically catches BOTH mistakes:
//  1. Private data or wire transit left unencrypted / static-keyed ("该加密的没加密")
//  2. Public open knowledge/headers needlessly encrypted ("不该加密的加密了", breaking dedup/speed)
func AuditEncryptionBoundary(items []BoundaryAuditItem) (allOK bool, violations []BoundaryAuditItem) {
	for i := range items {
		it := &items[i]
		switch it.Class {
		case PrivacyPublicOpen:
			if it.IsEncrypted {
				it.Compliant = false
				it.Reason = "OVER_ENCRYPTED: public open artifact should stay plaintext+hashed for global CAS dedup & zero-trust verification"
				violations = append(violations, *it)
			} else {
				it.Compliant = true
				it.Reason = "OK: open integrity-verified"
			}
		case PrivacyPersonalSecret:
			if !it.IsEncrypted {
				it.Compliant = false
				it.Reason = "UNDER_ENCRYPTED: personal private artifact MUST be AES-256-GCM encrypted with shreddable key"
				violations = append(violations, *it)
			} else {
				it.Compliant = true
				it.Reason = "OK: private encrypted"
			}
		case PrivacyWireTransit:
			if !it.IsEncrypted || !it.UsesPFS {
				it.Compliant = false
				it.Reason = "WEAK_WIRE_SECURITY: network transit MUST use encryption + X25519 Perfect Forward Secrecy"
				violations = append(violations, *it)
			} else {
				it.Compliant = true
				it.Reason = "OK: PFS wire encrypted"
			}
		}
	}
	return len(violations) == 0, violations
}

// Private Encrypted .xyz Container ("XYZE\x00\x00\x00\x02"):
// Closes the exact gap we caught in our self-audit: public .xyz files stay open & deduplicatable,
// while PERSONAL/PRIVATE .xyz capsules seal their JSON payload inside AES-256-GCM!
// Layout: Magic(8) | OuterSHA256(32) | Nonce(12) | AES-256-GCM(PortableCapsule JSON)
var xyzPrivateMagic = [8]byte{'X', 'Y', 'Z', 'E', 0x00, 0x00, 0x00, 0x02}

func ExportPrivateEncryptedXYZ(outPath string, key [32]byte, layers []*CoWLayer, store *ContentBlobStore) (string, error) {
	// Keep the unsealed capsule in memory. Only the XYZE container goes to disk.
	capObj, err := buildCoWCapsule(layers, store, nil)
	if err != nil {
		return "", err
	}

	plainJSON, err := json.Marshal(capObj)
	if err != nil {
		return "", err
	}
	blk, err := aes.NewCipher(key[:])
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(blk)
	if err != nil {
		return "", err
	}
	var nonce [12]byte
	if _, err := io.ReadFull(rand.Reader, nonce[:]); err != nil {
		return "", err
	}
	ct := gcm.Seal(nil, nonce[:], plainJSON, xyzPrivateMagic[:])
	body := append(nonce[:], ct...)
	outer := sha256.Sum256(body)

	out := make([]byte, 40+len(body))
	copy(out[0:8], xyzPrivateMagic[:])
	copy(out[8:40], outer[:])
	copy(out[40:], body)
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return "", err
	}
	if err := atomicWriteFile(outPath, out, 0o600); err != nil { // WINACL：原子写先收紧 ACL
		return "", err
	}
	return capObj.RootMerkleHex, nil
}

func ImportPrivateEncryptedXYZ(inPath string, key [32]byte) (PortableCapsule, error) {
	raw, err := os.ReadFile(inPath)
	if err != nil {
		return PortableCapsule{}, err
	}
	if len(raw) < 52 || subtle.ConstantTimeCompare(raw[0:8], xyzPrivateMagic[:]) != 1 {
		return PortableCapsule{}, fmt.Errorf("ERR_XYZE_BAD_MAGIC")
	}
	gotOuter := sha256.Sum256(raw[40:])
	if subtle.ConstantTimeCompare(raw[8:40], gotOuter[:]) != 1 {
		return PortableCapsule{}, fmt.Errorf("ERR_XYZE_OUTER_TAMPERED")
	}
	blk, err := aes.NewCipher(key[:])
	if err != nil {
		return PortableCapsule{}, err
	}
	gcm, err := cipher.NewGCM(blk)
	if err != nil {
		return PortableCapsule{}, err
	}
	plain, err := gcm.Open(nil, raw[40:52], raw[52:], xyzPrivateMagic[:])
	if err != nil {
		return PortableCapsule{}, fmt.Errorf("ERR_XYZE_WRONG_KEY_OR_TAMPERED")
	}
	var capObj PortableCapsule
	if err := json.Unmarshal(plain, &capObj); err != nil {
		return PortableCapsule{}, err
	}
	if ComputeCapsuleRootV2(capObj.Branches) != capObj.RootMerkleHex {
		return PortableCapsule{}, fmt.Errorf("ERR_XYZE_ROOT_MISMATCH")
	}
	return capObj, nil
}

// CanonicalModule is one of the 5 clean permanent modules of the XYZ Sovereign Living Kernel
// (replacing scattered draft folders with an automatic, self-organizing 5-module taxonomy).
type CanonicalModule string

const (
	ModStorage CanonicalModule = "kernel/storage"
	ModFormat  CanonicalModule = "kernel/format"
	ModCrypto  CanonicalModule = "kernel/crypto"
	ModNet     CanonicalModule = "kernel/net"
	ModLife    CanonicalModule = "kernel/life"
	ModCommons CanonicalModule = "kernel/commons"
	ModReality CanonicalModule = "kernel/reality"
)

// HygieneReport automatically maps every source file to its canonical module and flags
// superseded/mergeable files so the codebase stays lean,大道至简, and never bloats silently.
type HygieneReport struct {
	ModuleCounts map[CanonicalModule]int
	MergeHints   []string
	TotalGoFiles int
}

func ClassifyFileToCanonicalModule(filename string) CanonicalModule {
	f := strings.ToLower(filepath.Base(filename))
	switch {
	case strings.Contains(f, "reality"):
		return ModReality
	case strings.Contains(f, "commons") || strings.Contains(f, "wish"):
		return ModCommons
	case strings.Contains(f, "index") || strings.Contains(f, "mmap") || strings.Contains(f, "lsm") || strings.Contains(f, "wal") || strings.Contains(f, "dag") || strings.Contains(f, "group_commit") || strings.Contains(f, "live_compressed") || strings.Contains(f, "unified_ultimate") || strings.Contains(f, "fast_core"):
		return ModStorage
	case strings.Contains(f, "capsule") || strings.Contains(f, "cow_") || strings.Contains(f, "envelope") || strings.Contains(f, "card"):
		return ModFormat
	case strings.Contains(f, "pfs") || strings.Contains(f, "pq") || strings.Contains(f, "vault") || strings.Contains(f, "consent") || strings.Contains(f, "shred") || strings.Contains(f, "hygiene"):
		return ModCrypto
	case strings.Contains(f, "transport") || strings.Contains(f, "reed_solomon") || strings.Contains(f, "merkle_delta") || strings.Contains(f, "navigator") || strings.Contains(f, "socks5") || strings.Contains(f, "uds_bus"):
		return ModNet
	default:
		return ModLife
	}
}

// RunCodebaseHygieneAudit scans a directory of Go files and outputs the 5-module map + merge hints.
func RunCodebaseHygieneAudit(dir string) (HygieneReport, error) {
	rep := HygieneReport{ModuleCounts: make(map[CanonicalModule]int)}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return rep, err
	}
	present := make(map[string]bool)
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".go") || strings.HasSuffix(e.Name(), "_test.go") {
			continue
		}
		rep.TotalGoFiles++
		present[e.Name()] = true
		mod := ClassifyFileToCanonicalModule(e.Name())
		rep.ModuleCounts[mod]++
	}
	if present["sharded_mmap_wal.go"] && present["live_compressed_store.go"] && !present["unified_ultimate_store.go"] {
		rep.MergeHints = append(rep.MergeHints, "UNIFY_CANDIDATE: unify sharded_mmap_wal.go checkpoint.midx into live_compressed_store.go")
	}
	sort.Strings(rep.MergeHints)
	return rep, nil
}
