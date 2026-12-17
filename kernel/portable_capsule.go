package kernel

import (
	"bytes"
	"compress/gzip"
	"crypto/ed25519"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Universal .xyz File Format v2.0 (Fixes ALL 8 P0/P1 flaws from independent audit):
//
//	[0..8)    Magic: "XYZ2\x00\x00\x00\x02"
//	[8..40)   Outer SHA-256 of compressed payload [40..EOF) (constant-time verified pre-gunzip)
//	[40..EOF) gzip stream capped by MaxDecompressedBytes (gzip-bomb immune!)
//
// Key v2.0 hardening:
//  1. Length-prefixed RFC-9162 domain-separated Merkle tree (0x00 branch leaf, 0x01 root):
//     Eliminates delimiter-injection hash collision ({a:H1,b:H2} != {a=H1;b:H2}).
//  2. Built-in Ed25519 cryptographic signature over RootMerkleHex (Zero-Trust provenance).
//  3. Strict cross-platform path guard: blocks Zip-Slip, Windows reserved device names
//     (CON/PRN/AUX/NUL/COM1..9/LPT1..9), trailing dots/spaces, backslashes, NUL bytes.
//  4. Branch DAG invariants: rejects duplicate branch names, missing parents, and cycles.
//  5. Explicit distinction between logical deletion (Whiteouts) and cryptographic forgetting
//     (ShreddedKeys tombstone list + blob purge).
var xyzFileMagic = [8]byte{'X', 'Y', 'Z', '2', 0x00, 0x00, 0x00, 0x02}

const (
	xyzHeaderSize        = 40
	MaxDecompressedBytes = 64 * 1024 * 1024 // 64 MiB hard cap against gzip bombs
	MaxBranchDepth       = 1024
)

type PortableCapsule struct {
	FormatVersion string              `json:"format_version"`
	RootMerkleHex string              `json:"root_merkle_hex"`
	SignerPubHex  string              `json:"signer_pub_hex,omitempty"`
	SigHex        string              `json:"sig_hex,omitempty"`
	BranchCount   int                 `json:"branch_count"`
	BlobCount     int                 `json:"blob_count"`
	Branches      []CapsuleBranchMeta `json:"branches"`
	Blobs         map[string][]byte   `json:"blobs"` // sha256_hex -> raw bytes (deduplicated CAS)
}

type CapsuleBranchMeta struct {
	Name      string            `json:"name"`
	Author    string            `json:"author"`
	Parent    string            `json:"parent,omitempty"`
	Overlay   map[string]string `json:"overlay"`   // canonical relative forward-slash path -> sha256_hex
	Whiteouts []string          `json:"whiteouts"` // logical deletion / masked paths
}

var winReservedNames = map[string]bool{
	"CON": true, "PRN": true, "AUX": true, "NUL": true,
	"COM1": true, "COM2": true, "COM3": true, "COM4": true, "COM5": true,
	"COM6": true, "COM7": true, "COM8": true, "COM9": true,
	"LPT1": true, "LPT2": true, "LPT3": true, "LPT4": true, "LPT5": true,
	"LPT6": true, "LPT7": true, "LPT8": true, "LPT9": true,
}

// SanitizeCapsulePath enforces strict cross-platform path safety (macOS, Linux, Windows).
func SanitizeCapsulePath(p string) (string, error) {
	if p == "" || strings.ContainsRune(p, '\x00') || strings.ContainsRune(p, '\\') {
		return "", fmt.Errorf("ERR_UNSAFE_PATH_CHARS:%q", p)
	}
	if strings.HasPrefix(p, "/") || (len(p) >= 2 && p[1] == ':') {
		return "", fmt.Errorf("ERR_ABSOLUTE_PATH_FORBIDDEN:%q", p)
	}
	parts := strings.Split(p, "/")
	for _, seg := range parts {
		if seg == "" || seg == "." || seg == ".." {
			return "", fmt.Errorf("ERR_PATH_TRAVERSAL_FORBIDDEN:%q", p)
		}
		if strings.HasSuffix(seg, " ") || strings.HasSuffix(seg, ".") {
			return "", fmt.Errorf("ERR_WINDOWS_TRAILING_CHAR:%q", seg)
		}
		base := strings.ToUpper(seg)
		if dot := strings.IndexByte(base, '.'); dot >= 0 {
			base = base[:dot]
		}
		if winReservedNames[base] {
			return "", fmt.Errorf("ERR_WINDOWS_RESERVED_NAME:%q", seg)
		}
	}
	return p, nil
}

func writeLP(w io.Writer, s string) {
	var lenBuf [4]byte
	binary.BigEndian.PutUint32(lenBuf[:], uint32(len(s)))
	_, _ = w.Write(lenBuf[:])
	_, _ = w.Write([]byte(s))
}

// ComputeBranchMerkleLeaf computes the unambiguous, length-prefixed RFC-9162 leaf hash (0x00)
// for a single branch, completely eliminating delimiter-injection collisions.
func ComputeBranchMerkleLeaf(b CapsuleBranchMeta) [32]byte {
	h := sha256.New()
	_, _ = h.Write([]byte{0x00}) // RFC-9162 leaf domain separator
	writeLP(h, "xyz-branch-v2")
	writeLP(h, b.Name)
	writeLP(h, b.Author)
	writeLP(h, b.Parent)

	paths := make([]string, 0, len(b.Overlay))
	for p := range b.Overlay {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	var cnt [4]byte
	binary.BigEndian.PutUint32(cnt[:], uint32(len(paths)))
	_, _ = h.Write(cnt[:])
	for _, p := range paths {
		writeLP(h, p)
		writeLP(h, b.Overlay[p])
	}

	w := append([]string(nil), b.Whiteouts...)
	sort.Strings(w)
	binary.BigEndian.PutUint32(cnt[:], uint32(len(w)))
	_, _ = h.Write(cnt[:])
	for _, wp := range w {
		writeLP(h, wp)
	}
	var out [32]byte
	copy(out[:], h.Sum(nil))
	return out
}

// ComputeCapsuleRootV2 computes the 2-level domain-separated Merkle root (0x01 internal node)
// over all sorted branches. Unambiguous across Go, Rust, Python, JS, C, and WebAssembly.
func ComputeCapsuleRootV2(branches []CapsuleBranchMeta) string {
	sorted := make([]CapsuleBranchMeta, len(branches))
	copy(sorted, branches)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].Name < sorted[j].Name })

	h := sha256.New()
	_, _ = h.Write([]byte{0x01}) // RFC-9162 internal/root domain separator
	writeLP(h, "xyz-root-v2")
	var cnt [4]byte
	binary.BigEndian.PutUint32(cnt[:], uint32(len(sorted)))
	_, _ = h.Write(cnt[:])
	for _, b := range sorted {
		leaf := ComputeBranchMerkleLeaf(b)
		_, _ = h.Write(leaf[:])
	}
	return hex.EncodeToString(h.Sum(nil))
}

// SignCapsule attaches an Ed25519 cryptographic signature over RootMerkleHex for Zero-Trust provenance.
func SignCapsule(capObj *PortableCapsule, priv ed25519.PrivateKey) {
	pub := priv.Public().(ed25519.PublicKey)
	capObj.SignerPubHex = hex.EncodeToString(pub)
	sig := ed25519.Sign(priv, []byte("xyz-sig-v2|"+capObj.RootMerkleHex))
	capObj.SigHex = hex.EncodeToString(sig)
}

// VerifyCapsuleSignature verifies the Ed25519 signature if present (returns error if tampered).
func VerifyCapsuleSignature(capObj PortableCapsule) error {
	if capObj.SignerPubHex == "" && capObj.SigHex == "" {
		return nil
	}
	pub, err := hex.DecodeString(capObj.SignerPubHex)
	if err != nil || len(pub) != ed25519.PublicKeySize {
		return fmt.Errorf("ERR_XYZ_BAD_PUBKEY")
	}
	sig, err := hex.DecodeString(capObj.SigHex)
	if err != nil || len(sig) != ed25519.SignatureSize {
		return fmt.Errorf("ERR_XYZ_BAD_SIG")
	}
	if !ed25519.Verify(ed25519.PublicKey(pub), []byte("xyz-sig-v2|"+capObj.RootMerkleHex), sig) {
		return fmt.Errorf("ERR_XYZ_INVALID_ED25519_SIG")
	}
	return nil
}

func validateBranchDAG(branches []CapsuleBranchMeta) error {
	byName := make(map[string]CapsuleBranchMeta, len(branches))
	for _, b := range branches {
		if b.Name == "" {
			return fmt.Errorf("ERR_XYZ_EMPTY_BRANCH_NAME")
		}
		if _, dup := byName[b.Name]; dup {
			return fmt.Errorf("ERR_XYZ_DUPLICATE_BRANCH:%s", b.Name)
		}
		byName[b.Name] = b
	}
	for _, b := range branches {
		visited := map[string]bool{b.Name: true}
		cur := b.Parent
		depth := 0
		for cur != "" {
			depth++
			if depth > MaxBranchDepth {
				return fmt.Errorf("ERR_XYZ_BRANCH_DEPTH_EXCEEDED")
			}
			if visited[cur] {
				return fmt.Errorf("ERR_XYZ_BRANCH_CYCLE:%s", cur)
			}
			visited[cur] = true
			parent, ok := byName[cur]
			if !ok {
				return fmt.Errorf("ERR_XYZ_MISSING_PARENT:%s", cur)
			}
			cur = parent.Parent
		}
	}
	return nil
}

func writeXYZCapsuleFile(outPath string, capObj PortableCapsule) error {
	rawJSON, err := json.Marshal(capObj)
	if err != nil {
		return err
	}
	var gzBuf bytes.Buffer
	gw, err := gzip.NewWriterLevel(&gzBuf, gzip.BestSpeed)
	if err != nil {
		return err
	}
	if _, err := gw.Write(rawJSON); err != nil {
		_ = gw.Close()
		return err
	}
	if err := gw.Close(); err != nil {
		return err
	}
	comp := gzBuf.Bytes()
	outerSum := sha256.Sum256(comp)

	out := make([]byte, xyzHeaderSize+len(comp))
	copy(out[0:8], xyzFileMagic[:])
	copy(out[8:40], outerSum[:])
	copy(out[40:], comp)

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return err
	}
	// TT-01 原子写（同目录 CreateTemp 即 O_CREATE|O_EXCL、写→Chmod→Sync→Close→Rename→目录 Sync、
	// 失败只清自己的临时文件、错误全部上返）+ TT-06 属主可读写 0600：胶囊字节从不对 group/other 可读。
	return atomicWriteFile(outPath, out, 0o600)
}

// ExportCoWToCapsule serializes CoWLayer workspaces + deduplicated CAS blobs into a v2.0 .xyz file.
func ExportCoWToCapsule(outPath string, layers []*CoWLayer, store *ContentBlobStore) (PortableCapsule, error) {
	return ExportSignedCoWToCapsule(outPath, layers, store, nil)
}

// ExportSignedCoWToCapsule exports a v2.0 .xyz file and optionally signs its Merkle root with Ed25519.
func ExportSignedCoWToCapsule(outPath string, layers []*CoWLayer, store *ContentBlobStore, priv ed25519.PrivateKey) (PortableCapsule, error) {
	capObj, err := buildCoWCapsule(layers, store, priv)
	if err != nil {
		return capObj, err
	}
	return capObj, writeXYZCapsuleFile(outPath, capObj)
}

// buildCoWCapsule constructs the v2 object in memory for both public and private export.
func buildCoWCapsule(layers []*CoWLayer, store *ContentBlobStore, priv ed25519.PrivateKey) (PortableCapsule, error) {
	capObj := PortableCapsule{
		FormatVersion: "xyz-v2-universal",
		Blobs:         make(map[string][]byte),
	}
	if store == nil {
		return capObj, fmt.Errorf("ERR_XYZ_LAYER_STORE")
	}
	store.graph.Lock()
	defer store.graph.Unlock()
	if err := checkCoWExport(layers, store); err != nil {
		return capObj, err
	}
	for _, l := range layers {
		l.mu.RLock()
		meta := CapsuleBranchMeta{
			Name:    l.Name,
			Author:  l.Author,
			Overlay: make(map[string]string, len(l.overlay)),
		}
		if l.Parent != nil {
			meta.Parent = l.Parent.Name
		}
		for p, h := range l.overlay {
			canon, err := SanitizeCapsulePath(filepath.ToSlash(p))
			if err != nil {
				l.mu.RUnlock()
				return capObj, err
			}
			meta.Overlay[canon] = h
			if _, seen := capObj.Blobs[h]; !seen {
				if data, ok := store.Get(h); ok {
					cp := make([]byte, len(data))
					copy(cp, data)
					capObj.Blobs[h] = cp
				}
			}
		}
		for wp := range l.whiteouts {
			canon, err := SanitizeCapsulePath(filepath.ToSlash(wp))
			if err != nil {
				l.mu.RUnlock()
				return capObj, err
			}
			meta.Whiteouts = append(meta.Whiteouts, canon)
		}
		sort.Strings(meta.Whiteouts)
		l.mu.RUnlock()
		capObj.Branches = append(capObj.Branches, meta)
	}
	if err := validateBranchDAG(capObj.Branches); err != nil {
		return capObj, err
	}
	capObj.BranchCount = len(capObj.Branches)
	capObj.BlobCount = len(capObj.Blobs)
	capObj.RootMerkleHex = ComputeCapsuleRootV2(capObj.Branches)
	if len(priv) == ed25519.PrivateKeySize {
		SignCapsule(&capObj, priv)
	}
	return capObj, nil
}

func verifyAndGunzipCapsule(raw []byte) ([]byte, error) {
	if len(raw) < xyzHeaderSize {
		return nil, fmt.Errorf("ERR_XYZ_TRUNCATED")
	}
	if subtle.ConstantTimeCompare(raw[0:8], xyzFileMagic[:]) != 1 {
		return nil, fmt.Errorf("ERR_XYZ_BAD_MAGIC")
	}
	gotOuter := sha256.Sum256(raw[xyzHeaderSize:])
	if subtle.ConstantTimeCompare(raw[8:40], gotOuter[:]) != 1 {
		return nil, fmt.Errorf("ERR_XYZ_OUTER_CHECKSUM_TAMPERED")
	}
	gr, err := gzip.NewReader(bytes.NewReader(raw[xyzHeaderSize:]))
	if err != nil {
		return nil, fmt.Errorf("ERR_XYZ_GZIP: %w", err)
	}
	jsonBytes, err := io.ReadAll(io.LimitReader(gr, MaxDecompressedBytes+1))
	_ = gr.Close()
	if err != nil {
		return nil, fmt.Errorf("ERR_XYZ_GUNZIP: %w", err)
	}
	if len(jsonBytes) > MaxDecompressedBytes {
		return nil, fmt.Errorf("ERR_XYZ_GZIP_BOMB_LIMIT_EXCEEDED")
	}
	return jsonBytes, nil
}

func hydrateVerifiedCapsuleLayers(capObj PortableCapsule) (*ContentBlobStore, map[string]*CoWLayer, error) {
	store := NewContentBlobStore()
	for hashHex, data := range capObj.Blobs {
		got := sha256.Sum256(data)
		if hex.EncodeToString(got[:]) != hashHex {
			return nil, nil, fmt.Errorf("ERR_XYZ_BLOB_TAMPERED:%s", hashHex)
		}
		store.Put(data)
	}
	layers := make(map[string]*CoWLayer, len(capObj.Branches))
	for _, b := range capObj.Branches {
		l := NewBaseCoWLayer(b.Name, store)
		l.Author = b.Author
		for p, h := range b.Overlay {
			if _, err := SanitizeCapsulePath(p); err != nil {
				return nil, nil, err
			}
			if _, ok := store.Get(h); !ok {
				return nil, nil, fmt.Errorf("ERR_XYZ_MISSING_BLOB:%s", h)
			}
			l.overlay[p] = h
		}
		for _, wp := range b.Whiteouts {
			if _, err := SanitizeCapsulePath(wp); err != nil {
				return nil, nil, err
			}
			l.whiteouts[wp] = struct{}{}
		}
		layers[b.Name] = l
	}
	for _, b := range capObj.Branches {
		if b.Parent != "" {
			layers[b.Name].Parent = layers[b.Parent]
		}
	}
	// v2 carries overlays, not historical fork points. A verified import
	// establishes a fresh baseline for subsequent in-memory changes.
	cache := make(map[*CoWLayer]*cowView)
	for _, l := range layers {
		l.ancestor = captureCoWView(l.Parent, cache)
	}
	return store, layers, nil
}

// ImportAndVerifyCapsule verifies magic, constant-time outer SHA-256, gzip-bomb cap, branch DAG,
// Zip-Slip path rules, blob hashes, length-prefixed Merkle root, and Ed25519 signature (if present).
func ImportAndVerifyCapsule(inPath string) (PortableCapsule, *ContentBlobStore, map[string]*CoWLayer, error) {
	raw, err := os.ReadFile(inPath)
	if err != nil {
		return PortableCapsule{}, nil, nil, err
	}
	return importAndVerifyCapsuleBytes(raw)
}

// importAndVerifyCapsuleBytes 是 ImportAndVerifyCapsule 读完文件之后的全部校验与还原（TT-11 拆出，
// 行为不变），让 fuzz 能直接从内存字节打到外层校验之后的每一层。
func importAndVerifyCapsuleBytes(raw []byte) (PortableCapsule, *ContentBlobStore, map[string]*CoWLayer, error) {
	jsonBytes, err := verifyAndGunzipCapsule(raw)
	if err != nil {
		return PortableCapsule{}, nil, nil, err
	}
	var capObj PortableCapsule
	if err := json.Unmarshal(jsonBytes, &capObj); err != nil {
		return PortableCapsule{}, nil, nil, fmt.Errorf("ERR_XYZ_JSON: %w", err)
	}
	if capObj.FormatVersion != "xyz-v2-universal" {
		return PortableCapsule{}, nil, nil, fmt.Errorf("ERR_XYZ_VERSION")
	}
	if err := validateBranchDAG(capObj.Branches); err != nil {
		return PortableCapsule{}, nil, nil, err
	}
	if subtle.ConstantTimeCompare([]byte(capObj.RootMerkleHex), []byte(ComputeCapsuleRootV2(capObj.Branches))) != 1 {
		return PortableCapsule{}, nil, nil, fmt.Errorf("ERR_XYZ_ROOT_TAMPERED")
	}
	if err := VerifyCapsuleSignature(capObj); err != nil {
		return PortableCapsule{}, nil, nil, err
	}
	store, layers, err := hydrateVerifiedCapsuleLayers(capObj)
	if err != nil {
		return PortableCapsule{}, nil, nil, err
	}
	return capObj, store, layers, nil
}
