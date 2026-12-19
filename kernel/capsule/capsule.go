// Package capsule implements the zero-dependency Ring-0 universal .xyz v2.0
// verifiable container format (40-byte pre-gunzip SHA-256 header, 64 MiB gzip-bomb
// guard, n-ary single-layer root borrowing RFC 9162 0x00/0x01 domain-separation
// prefixes, Ed25519 provenance, and optional non-author Ed25519 co-signatures).
//
// Ring 0 invariant: zero internal imports from xyz-kernel and zero external dependencies.
package capsule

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
	"sort"
	"strings"
)

var Magic = [8]byte{'X', 'Y', 'Z', '2', 0x00, 0x00, 0x00, 0x02}

const (
	HeaderSize           = 40
	MaxDecompressedBytes = 64 * 1024 * 1024 // 64 MiB hard cap against gzip bombs
	MaxBranchDepth       = 1024
	FormatVersionV2      = "xyz-v2-universal"
)

// CoSignature attaches an independent non-author Ed25519 peer-review
// sign-off over RootMerkleHex without altering the underlying root hash.
type CoSignature struct {
	SignerPubHex string `json:"signer_pub_hex"`
	Role         string `json:"role"`
	SigHex       string `json:"sig_hex"`
}

// Capsule is the canonical .xyz v2.0 portable, content-addressed container.
type Capsule struct {
	FormatVersion string            `json:"format_version"`
	RootMerkleHex string            `json:"root_merkle_hex"`
	SignerPubHex  string            `json:"signer_pub_hex,omitempty"`
	SigHex        string            `json:"sig_hex,omitempty"`
	CoSignatures  []CoSignature     `json:"co_signatures,omitempty"`
	PQCSignatures []PQCSignature    `json:"pqc_signatures,omitempty"`
	BranchCount   int               `json:"branch_count"`
	BlobCount     int               `json:"blob_count"`
	Branches      []BranchMeta      `json:"branches"`
	Blobs         map[string][]byte `json:"blobs"`
}

// BranchMeta describes one overlay branch and its logical whiteouts.
type BranchMeta struct {
	Name      string            `json:"name"`
	Author    string            `json:"author"`
	Parent    string            `json:"parent,omitempty"`
	Overlay   map[string]string `json:"overlay"`
	Whiteouts []string          `json:"whiteouts"`
}

var winReservedNames = map[string]bool{
	"CON": true, "PRN": true, "AUX": true, "NUL": true,
	"COM1": true, "COM2": true, "COM3": true, "COM4": true, "COM5": true,
	"COM6": true, "COM7": true, "COM8": true, "COM9": true,
	"LPT1": true, "LPT2": true, "LPT3": true, "LPT4": true, "LPT5": true,
	"LPT6": true, "LPT7": true, "LPT8": true, "LPT9": true,
}

// SanitizePath enforces strict cross-platform path safety (macOS, Linux, Windows).
func SanitizePath(p string) (string, error) {
	if p == "" || strings.ContainsRune(p, '\x00') || strings.ContainsRune(p, '\\') {
		return "", fmt.Errorf("ERR_UNSAFE_PATH_CHARS:%q", p)
	}
	if strings.HasPrefix(p, "/") || (len(p) >= 2 && p[1] == ':') {
		return "", fmt.Errorf("ERR_ABSOLUTE_PATH_FORBIDDEN:%q", p)
	}
	for _, seg := range strings.Split(p, "/") {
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

// WriteLP writes a 4-byte big-endian length-prefixed string for unambiguous framing.
func WriteLP(w io.Writer, s string) {
	var lenBuf [4]byte
	binary.BigEndian.PutUint32(lenBuf[:], uint32(len(s)))
	_, _ = w.Write(lenBuf[:])
	_, _ = w.Write([]byte(s))
}

// ComputeBranchMerkleLeaf computes the length-prefixed leaf hash borrowing RFC 9162's 0x00 prefix.
func ComputeBranchMerkleLeaf(b BranchMeta) [32]byte {
	h := sha256.New()
	_, _ = h.Write([]byte{0x00})
	WriteLP(h, "xyz-branch-v2")
	WriteLP(h, b.Name)
	WriteLP(h, b.Author)
	WriteLP(h, b.Parent)

	paths := make([]string, 0, len(b.Overlay))
	for p := range b.Overlay {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	var cnt [4]byte
	binary.BigEndian.PutUint32(cnt[:], uint32(len(paths)))
	_, _ = h.Write(cnt[:])
	for _, p := range paths {
		WriteLP(h, p)
		WriteLP(h, b.Overlay[p])
	}

	w := append([]string(nil), b.Whiteouts...)
	sort.Strings(w)
	binary.BigEndian.PutUint32(cnt[:], uint32(len(w)))
	_, _ = h.Write(cnt[:])
	for _, wp := range w {
		WriteLP(h, wp)
	}
	var out [32]byte
	copy(out[:], h.Sum(nil))
	return out
}

// ComputeRootV2 computes the n-ary single-layer root borrowing RFC 9162's 0x01 prefix (not binary MTH).
func ComputeRootV2(branches []BranchMeta) string {
	sorted := make([]BranchMeta, len(branches))
	copy(sorted, branches)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].Name < sorted[j].Name })

	h := sha256.New()
	_, _ = h.Write([]byte{0x01})
	WriteLP(h, "xyz-root-v2")
	var cnt [4]byte
	binary.BigEndian.PutUint32(cnt[:], uint32(len(sorted)))
	_, _ = h.Write(cnt[:])
	for _, b := range sorted {
		leaf := ComputeBranchMerkleLeaf(b)
		_, _ = h.Write(leaf[:])
	}
	return hex.EncodeToString(h.Sum(nil))
}

// Sign attaches an Ed25519 provenance signature over RootMerkleHex.
func Sign(c *Capsule, priv ed25519.PrivateKey) {
	pub := priv.Public().(ed25519.PublicKey)
	c.SignerPubHex = hex.EncodeToString(pub)
	sig := ed25519.Sign(priv, []byte("xyz-sig-v2|"+c.RootMerkleHex))
	c.SigHex = hex.EncodeToString(sig)
}

func decodeEd25519Pub(pubHex string) ([32]byte, error) {
	var out [32]byte
	raw, err := hex.DecodeString(pubHex)
	if err != nil || len(raw) != ed25519.PublicKeySize {
		return out, fmt.Errorf("invalid pubkey")
	}
	copy(out[:], raw)
	return out, nil
}

// CoSign attaches an independent non-author Ed25519 co-signature (e.g. peer-reviewer, auditor).
func CoSign(c *Capsule, priv ed25519.PrivateKey, role string) error {
	if role == "" {
		return fmt.Errorf("ERR_XYZ_COSIG_EMPTY_ROLE")
	}
	pub := priv.Public().(ed25519.PublicKey)
	if c.SignerPubHex != "" {
		if authorPub, err := decodeEd25519Pub(c.SignerPubHex); err == nil && subtle.ConstantTimeCompare(authorPub[:], pub) == 1 {
			return fmt.Errorf("ERR_XYZ_COSIG_MUST_BE_NON_AUTHOR")
		}
	}
	sig := ed25519.Sign(priv, []byte("xyz-cosig-v2|"+c.RootMerkleHex+"|"+role))
	c.CoSignatures = append(c.CoSignatures, CoSignature{
		SignerPubHex: hex.EncodeToString(pub), Role: role, SigHex: hex.EncodeToString(sig),
	})
	return nil
}

// VerifySignature verifies the primary Ed25519 signature (if present) and all CoSignatures.
func VerifySignature(c Capsule) error {
	var authorPub [32]byte
	hasAuthor := false
	if c.SignerPubHex != "" || c.SigHex != "" {
		if err := verifyEd25519Hex(c.SignerPubHex, c.SigHex, "xyz-sig-v2|"+c.RootMerkleHex, "ERR_XYZ_BAD_PUBKEY", "ERR_XYZ_BAD_SIG", "ERR_XYZ_INVALID_ED25519_SIG"); err != nil {
			return err
		}
		var err error
		authorPub, err = decodeEd25519Pub(c.SignerPubHex)
		if err != nil {
			return fmt.Errorf("ERR_XYZ_BAD_PUBKEY")
		}
		hasAuthor = true
	}
	seen := make(map[[32]byte]bool, len(c.CoSignatures))
	for _, cs := range c.CoSignatures {
		if err := verifyCoSignature(c.RootMerkleHex, authorPub, hasAuthor, cs, seen); err != nil {
			return err
		}
	}
	return nil
}

func verifyCoSignature(rootHex string, authorPub [32]byte, hasAuthor bool, cs CoSignature, seen map[[32]byte]bool) error {
	if cs.Role == "" {
		return fmt.Errorf("ERR_XYZ_COSIG_EMPTY_ROLE")
	}
	csPub, err := decodeEd25519Pub(cs.SignerPubHex)
	if err != nil {
		return fmt.Errorf("ERR_XYZ_BAD_COSIG_PUBKEY")
	}
	if hasAuthor && subtle.ConstantTimeCompare(authorPub[:], csPub[:]) == 1 {
		return fmt.Errorf("ERR_XYZ_COSIG_MUST_BE_NON_AUTHOR")
	}
	if seen[csPub] {
		return fmt.Errorf("ERR_XYZ_COSIG_DUPLICATE_SIGNER")
	}
	seen[csPub] = true
	return verifyEd25519Hex(cs.SignerPubHex, cs.SigHex, "xyz-cosig-v2|"+rootHex+"|"+cs.Role, "ERR_XYZ_BAD_COSIG_PUBKEY", "ERR_XYZ_BAD_COSIG", "ERR_XYZ_INVALID_COSIG")
}

func verifyEd25519Hex(pubHex, sigHex, msg, errPub, errSig, errVerify string) error {
	pub, err := hex.DecodeString(pubHex)
	if err != nil || len(pub) != ed25519.PublicKeySize {
		return fmt.Errorf("%s", errPub)
	}
	sig, err := hex.DecodeString(sigHex)
	if err != nil || len(sig) != ed25519.SignatureSize {
		return fmt.Errorf("%s", errSig)
	}
	if !ed25519.Verify(ed25519.PublicKey(pub), []byte(msg), sig) {
		return fmt.Errorf("%s", errVerify)
	}
	return nil
}

// ValidateBranchDAG rejects empty/duplicate branch names, missing parents, and cycles.
func ValidateBranchDAG(branches []BranchMeta) error {
	byName := make(map[string]BranchMeta, len(branches))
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
		cur, depth := b.Parent, 0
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

// EncodeBytes serializes a Capsule into the canonical 40-byte-header .xyz v2.0 wire format.
func EncodeBytes(c Capsule) ([]byte, error) {
	rawJSON, err := json.Marshal(c)
	if err != nil {
		return nil, err
	}
	var gzBuf bytes.Buffer
	gw, err := gzip.NewWriterLevel(&gzBuf, gzip.BestSpeed)
	if err != nil {
		return nil, err
	}
	if _, err := gw.Write(rawJSON); err != nil {
		_ = gw.Close()
		return nil, err
	}
	if err := gw.Close(); err != nil {
		return nil, err
	}
	comp := gzBuf.Bytes()
	outerSum := sha256.Sum256(comp)
	out := make([]byte, HeaderSize+len(comp))
	copy(out[0:8], Magic[:])
	copy(out[8:40], outerSum[:])
	copy(out[40:], comp)
	return out, nil
}

// VerifyAndGunzip validates magic, constant-time pre-gunzip SHA-256, and gzip-bomb cap.
func VerifyAndGunzip(raw []byte) ([]byte, error) {
	if len(raw) < HeaderSize {
		return nil, fmt.Errorf("ERR_XYZ_TRUNCATED")
	}
	if subtle.ConstantTimeCompare(raw[0:8], Magic[:]) != 1 {
		return nil, fmt.Errorf("ERR_XYZ_BAD_MAGIC")
	}
	gotOuter := sha256.Sum256(raw[HeaderSize:])
	if subtle.ConstantTimeCompare(raw[8:40], gotOuter[:]) != 1 {
		return nil, fmt.Errorf("ERR_XYZ_OUTER_CHECKSUM_TAMPERED")
	}
	gr, err := gzip.NewReader(bytes.NewReader(raw[HeaderSize:]))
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

// DecodeAndVerifyBytes performs full fail-closed verification of raw .xyz v2.0 bytes.
func DecodeAndVerifyBytes(raw []byte) (Capsule, error) {
	jsonBytes, err := VerifyAndGunzip(raw)
	if err != nil {
		return Capsule{}, err
	}
	var c Capsule
	if err := json.Unmarshal(jsonBytes, &c); err != nil {
		return Capsule{}, fmt.Errorf("ERR_XYZ_JSON: %w", err)
	}
	if c.FormatVersion != FormatVersionV2 {
		return Capsule{}, fmt.Errorf("ERR_XYZ_VERSION")
	}
	if err := ValidateBranchDAG(c.Branches); err != nil {
		return Capsule{}, err
	}
	if subtle.ConstantTimeCompare([]byte(c.RootMerkleHex), []byte(ComputeRootV2(c.Branches))) != 1 {
		return Capsule{}, fmt.Errorf("ERR_XYZ_ROOT_TAMPERED")
	}
	if err := VerifySignature(c); err != nil {
		return Capsule{}, err
	}
	for hashHex, data := range c.Blobs {
		got := sha256.Sum256(data)
		if hex.EncodeToString(got[:]) != hashHex {
			return Capsule{}, fmt.Errorf("ERR_XYZ_BLOB_TAMPERED:%s", hashHex)
		}
	}
	for _, b := range c.Branches {
		for p, h := range b.Overlay {
			if _, err := SanitizePath(p); err != nil {
				return Capsule{}, err
			}
			if _, ok := c.Blobs[h]; !ok {
				return Capsule{}, fmt.Errorf("ERR_XYZ_MISSING_BLOB:%s", h)
			}
		}
		for _, wp := range b.Whiteouts {
			if _, err := SanitizePath(wp); err != nil {
				return Capsule{}, err
			}
		}
	}
	return c, nil
}
