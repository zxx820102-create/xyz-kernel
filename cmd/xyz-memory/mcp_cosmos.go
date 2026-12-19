package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	core "github.com/zxx820102-create/xyz-kernel/kernel"
	"github.com/zxx820102-create/xyz-kernel/kernel/chain"
)

type cosmosManifest struct {
	FormatVersion string    `json:"format_version"`
	Algorithm     string    `json:"algorithm"`
	Root          chain.Key `json:"root"`
	SrcSHA        string    `json:"src_sha256"`
	ProjectionSHA string    `json:"projection_sha256"`
	EdgesSHA      string    `json:"edges_sha256"`
	NodesSHA      string    `json:"nodes_sha256"`
	EdgeCount     int       `json:"edge_count"`
	NodeCount     int       `json:"node_count"`
}

type verifiedCosmos struct {
	path          string
	mtimeNano     int64
	size          int64
	capsuleSHA    string
	rootMerkleHex string
	signerPubHex  string
	manifest      cosmosManifest
	table         *chain.Table
}

var (
	cosmosCacheMu sync.Mutex
	cosmosCache   = map[string]*verifiedCosmos{}
)

func sha256HexBytes(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func stripCosmosEdgeIDs(edges []byte) ([]byte, error) {
	lines := strings.Split(strings.TrimSuffix(string(edges), "\n"), "\n")
	if len(lines) < 2 {
		return nil, errors.New("cosmos capsule edges.tsv missing rows")
	}
	var out strings.Builder
	for i, line := range lines {
		cols := strings.Split(line, "\t")
		if len(cols) != 18 {
			return nil, fmt.Errorf("cosmos capsule edges.tsv line %d has %d columns", i+1, len(cols))
		}
		if i == 0 && (cols[16] != "from_id" || cols[17] != "to_id") {
			return nil, errors.New("cosmos capsule edges.tsv bad header")
		}
		out.WriteString(strings.Join(cols[:16], "\t"))
		out.WriteByte('\n')
	}
	return []byte(out.String()), nil
}

// loadVerifiedCosmos loads and fail-closed verifies a public ADR 0005 cosmos.xyz
// capsule with (mtime, size) caching. Private .xyze records are never mixed in.
func loadVerifiedCosmos(path string) (*verifiedCosmos, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	cosmosCacheMu.Lock()
	if c, ok := cosmosCache[path]; ok && c.mtimeNano == info.ModTime().UnixNano() && c.size == info.Size() {
		cosmosCacheMu.Unlock()
		return c, nil
	}
	cosmosCacheMu.Unlock()

	capObj, _, layers, err := core.ImportAndVerifyCapsule(path)
	if err != nil {
		return nil, fmt.Errorf("cosmos capsule verify failed: %w", err)
	}
	if len(capObj.Branches) != 1 || capObj.Branches[0].Name != "cosmos-chain" {
		return nil, errors.New("cosmos capsule must contain exactly one cosmos-chain branch")
	}
	if len(capObj.Branches[0].Overlay) != 3 {
		return nil, errors.New("cosmos capsule must contain exactly 3 files")
	}
	layer := layers["cosmos-chain"]
	edges, _, okE := layer.Read("edges.tsv")
	nodes, _, okN := layer.Read("nodes.tsv")
	mRaw, _, okM := layer.Read("manifest.json")
	if !okE || !okN || !okM {
		return nil, errors.New("cosmos capsule missing required blobs")
	}
	var cm cosmosManifest
	if err := json.Unmarshal(mRaw, &cm); err != nil {
		return nil, fmt.Errorf("cosmos capsule manifest invalid: %w", err)
	}
	if cm.FormatVersion != "xyz-chain-v1" || cm.Algorithm != chain.Algorithm {
		return nil, errors.New("cosmos capsule unsupported format or algorithm")
	}
	if sha256HexBytes(edges) != cm.EdgesSHA || sha256HexBytes(nodes) != cm.NodesSHA {
		return nil, errors.New("cosmos capsule table hash mismatch")
	}
	proj, err := stripCosmosEdgeIDs(edges)
	if err != nil {
		return nil, err
	}
	if sha256HexBytes(proj) != cm.ProjectionSHA {
		return nil, errors.New("cosmos capsule projection hash mismatch")
	}
	tbl, err := chain.Load(proj)
	if err != nil {
		return nil, err
	}
	reEdges, reNodes := tbl.Tables()
	if !bytes.Equal(reEdges, edges) || !bytes.Equal(reNodes, nodes) {
		return nil, errors.New("cosmos capsule deterministic rebuild mismatch")
	}
	rawCap, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	vc := &verifiedCosmos{
		path:          path,
		mtimeNano:     info.ModTime().UnixNano(),
		size:          info.Size(),
		capsuleSHA:    sha256HexBytes(rawCap),
		rootMerkleHex: capObj.RootMerkleHex,
		signerPubHex:  capObj.SignerPubHex,
		manifest:      cm,
		table:         tbl,
	}
	cosmosCacheMu.Lock()
	cosmosCache[path] = vc
	cosmosCacheMu.Unlock()
	return vc, nil
}

// discoverCausalCapsules returns all read-only ADR 0005 causal cartridges:
// optional <parent>/cosmos.xyz plus sorted *.xyz cartridges in <parent>/capsules/.
func discoverCausalCapsules(vaultDir string) []string {
	parent := filepath.Dir(filepath.Clean(vaultDir))
	var out []string
	primary := filepath.Join(parent, "cosmos.xyz")
	if info, err := os.Stat(primary); err == nil && info.Mode().IsRegular() {
		out = append(out, primary)
	}
	entries, err := os.ReadDir(filepath.Join(parent, "capsules"))
	if err == nil {
		var extras []string
		for _, e := range entries {
			if !e.IsDir() && strings.HasSuffix(e.Name(), ".xyz") {
				extras = append(extras, filepath.Join(parent, "capsules", e.Name()))
			}
		}
		sort.Strings(extras)
		out = append(out, extras...)
	}
	return out
}

// discoverDefaultCosmos returns the first discovered read-only causal cartridge next to vaultDir.
func discoverDefaultCosmos(vaultDir string) string {
	caps := discoverCausalCapsules(vaultDir)
	if len(caps) == 0 {
		return ""
	}
	return caps[0]
}

func loadVerifiedCosmosForVault(vaultDir, path string) (*verifiedCosmos, error) {
	vc, err := loadVerifiedCosmos(path)
	if err != nil {
		return nil, err
	}
	if err := enforceTrustedSigner(vaultDir, vc.signerPubHex); err != nil {
		return nil, err
	}
	return vc, nil
}

func cosmosSummaryMap(vc *verifiedCosmos) map[string]any {
	rep := vc.table.Reach()
	m := map[string]any{
		"name":              strings.TrimSuffix(filepath.Base(vc.path), ".xyz"),
		"capsule_sha256":    vc.capsuleSHA,
		"root_merkle_hex":   vc.rootMerkleHex,
		"root":              vc.manifest.Root,
		"edges":             vc.manifest.EdgeCount,
		"nodes":             vc.manifest.NodeCount,
		"a_reach":           rep.A.Count,
		"b_reach":           rep.B.Count,
		"b_weak_components": rep.B.WeakComponents,
	}
	if vc.signerPubHex != "" {
		m["signer_pub_hex"] = vc.signerPubHex
	}
	return m
}

func resolveCosmosPathForVault(vaultDir string, paths []string, capsuleName, target, mode string) (string, chain.Path, error) {
	var lastErr error
	matchedAny := false
	for _, p := range paths {
		base := filepath.Base(p)
		stem := strings.TrimSuffix(base, ".xyz")
		if capsuleName != "" && capsuleName != base && capsuleName != stem {
			continue
		}
		matchedAny = true
		vc, err := loadVerifiedCosmosForVault(vaultDir, p)
		if err != nil {
			return "", chain.Path{}, err
		}
		res, err := vc.table.Path(mode, target)
		if err == nil {
			return stem, res, nil
		}
		lastErr = err
	}
	if !matchedAny {
		return "", chain.Path{}, errors.New("requested causal cartridge not found")
	}
	return "", chain.Path{}, lastErr
}

func mcpCosmosPaths(dir, cosmosPath string) []string {
	if cosmosPath != "" {
		if discovered := discoverCausalCapsules(dir); len(discovered) > 1 && discovered[0] == cosmosPath {
			return discovered
		}
		return []string{cosmosPath}
	}
	return nil
}

func handleMCPCosmosReach(dir, cosmosPath string, id any) mcpResponse {
	paths := mcpCosmosPaths(dir, cosmosPath)
	cartridges := make([]map[string]any, 0, len(paths))
	for _, p := range paths {
		vc, err := loadVerifiedCosmosForVault(dir, p)
		if err != nil {
			return mcpErrorResp(id, mcpErrServer, err.Error())
		}
		cartridges = append(cartridges, cosmosSummaryMap(vc))
	}
	out := map[string]any{}
	for k, v := range cartridges[0] {
		out[k] = v
	}
	if len(cartridges) > 1 {
		out["cartridges"] = cartridges
	}
	payload, _ := json.Marshal(out)
	return mcpResponse{JSONRPC: "2.0", ID: id, Result: map[string]any{"content": []map[string]string{{"type": "text", "text": string(payload)}}}}
}

func handleMCPCosmosPath(dir, cosmosPath string, id any, capsuleName, target, mode string) mcpResponse {
	if strings.TrimSpace(target) == "" {
		return mcpErrorResp(id, mcpErrInvalidParams, "target is required")
	}
	if mode == "" {
		mode = "B"
	}
	_, p, err := resolveCosmosPathForVault(dir, mcpCosmosPaths(dir, cosmosPath), capsuleName, target, mode)
	if err != nil {
		return mcpErrorResp(id, mcpErrServer, err.Error())
	}
	payload, _ := json.Marshal(p)
	return mcpResponse{JSONRPC: "2.0", ID: id, Result: map[string]any{"content": []map[string]string{{"type": "text", "text": string(payload)}}}}
}
