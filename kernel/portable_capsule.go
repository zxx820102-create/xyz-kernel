package kernel

import (
	"crypto/ed25519"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"

	"github.com/zxx820102-create/xyz-kernel/kernel/capsule"
)

var xyzFileMagic = capsule.Magic

const (
	xyzHeaderSize        = capsule.HeaderSize
	MaxDecompressedBytes = capsule.MaxDecompressedBytes
	MaxBranchDepth       = capsule.MaxBranchDepth
)

type PortableCapsule = capsule.Capsule
type CapsuleBranchMeta = capsule.BranchMeta
type CapsuleCoSignature = capsule.CoSignature

func SanitizeCapsulePath(p string) (string, error)      { return capsule.SanitizePath(p) }
func writeLP(w io.Writer, s string)                     { capsule.WriteLP(w, s) }
func verifyAndGunzipCapsule(raw []byte) ([]byte, error) { return capsule.VerifyAndGunzip(raw) }
func validateBranchDAG(branches []CapsuleBranchMeta) error {
	return capsule.ValidateBranchDAG(branches)
}
func ComputeBranchMerkleLeaf(b CapsuleBranchMeta) [32]byte { return capsule.ComputeBranchMerkleLeaf(b) }
func ComputeCapsuleRootV2(branches []CapsuleBranchMeta) string {
	return capsule.ComputeRootV2(branches)
}
func SignCapsule(capObj *PortableCapsule, priv ed25519.PrivateKey) { capsule.Sign(capObj, priv) }
func CoSignCapsule(capObj *PortableCapsule, priv ed25519.PrivateKey, role string) error {
	return capsule.CoSign(capObj, priv, role)
}
func VerifyCapsuleSignature(capObj PortableCapsule) error { return capsule.VerifySignature(capObj) }

func writeXYZCapsuleFile(outPath string, capObj PortableCapsule) error {
	out, err := capsule.EncodeBytes(capObj)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return err
	}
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

func buildCoWCapsule(layers []*CoWLayer, store *ContentBlobStore, priv ed25519.PrivateKey) (PortableCapsule, error) {
	capObj := PortableCapsule{
		FormatVersion: capsule.FormatVersionV2,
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
	if err := capsule.ValidateBranchDAG(capObj.Branches); err != nil {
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

func hydrateVerifiedCapsuleLayers(capObj PortableCapsule) (*ContentBlobStore, map[string]*CoWLayer, error) {
	store := NewContentBlobStore()
	for _, data := range capObj.Blobs {
		store.Put(data)
	}
	layers := make(map[string]*CoWLayer, len(capObj.Branches))
	for _, b := range capObj.Branches {
		l := NewBaseCoWLayer(b.Name, store)
		l.Author = b.Author
		for p, h := range b.Overlay {
			l.overlay[p] = h
		}
		for _, wp := range b.Whiteouts {
			l.whiteouts[wp] = struct{}{}
		}
		layers[b.Name] = l
	}
	for _, b := range capObj.Branches {
		if b.Parent != "" {
			layers[b.Name].Parent = layers[b.Parent]
		}
	}
	cache := make(map[*CoWLayer]*cowView)
	for _, l := range layers {
		l.ancestor = captureCoWView(l.Parent, cache)
	}
	return store, layers, nil
}

// ImportAndVerifyCapsule verifies magic, constant-time outer SHA-256, gzip-bomb cap, branch DAG,
// Zip-Slip path rules, blob hashes, length-prefixed Merkle root, and Ed25519 signatures.
func ImportAndVerifyCapsule(inPath string) (PortableCapsule, *ContentBlobStore, map[string]*CoWLayer, error) {
	raw, err := os.ReadFile(inPath)
	if err != nil {
		return PortableCapsule{}, nil, nil, err
	}
	return importAndVerifyCapsuleBytes(raw)
}

func importAndVerifyCapsuleBytes(raw []byte) (PortableCapsule, *ContentBlobStore, map[string]*CoWLayer, error) {
	capObj, err := capsule.DecodeAndVerifyBytes(raw)
	if err != nil {
		return PortableCapsule{}, nil, nil, err
	}
	store, layers, err := hydrateVerifiedCapsuleLayers(capObj)
	if err != nil {
		return PortableCapsule{}, nil, nil, err
	}
	return capObj, store, layers, nil
}
