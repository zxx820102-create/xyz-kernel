package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"

	core "github.com/zxx820102-create/xyz-kernel/kernel"
	"github.com/zxx820102-create/xyz-kernel/kernel/chain"
)

const (
	chainCapsuleBranch = "cosmos-chain"
	chainCapsuleAuthor = "xyz-chain"
	chainCapsuleFormat = "xyz-chain-v1"
)

// chainCapsuleManifest is the deterministic, host-path-free manifest embedded
// inside an ADR 0005 .xyz v2.0 cosmic chain snapshot capsule.
type chainCapsuleManifest struct {
	FormatVersion string    `json:"format_version"`
	Algorithm     string    `json:"algorithm"`
	Root          chain.Key `json:"root"`
	Source        string    `json:"source"`
	SrcSHA        string    `json:"src_sha256"`
	ProjectionSHA string    `json:"projection_sha256"`
	EdgesSHA      string    `json:"edges_sha256"`
	NodesSHA      string    `json:"nodes_sha256"`
	EdgeCount     int       `json:"edge_count"`
	NodeCount     int       `json:"node_count"`
}

type chainCapsuleReceipt struct {
	Status        string    `json:"status"`
	Capsule       string    `json:"capsule"`
	CapsuleSHA    string    `json:"capsule_sha256"`
	RootMerkleHex string    `json:"root_merkle_hex"`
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

func sha256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func runChainPack(srcPath, outPath string, enc *json.Encoder) error {
	raw, err := os.ReadFile(srcPath)
	if err != nil {
		return err
	}
	t, err := chain.Load(raw)
	if err != nil {
		return err
	}
	edges, nodes := t.Tables()
	m := t.Manifest()
	cm := chainCapsuleManifest{
		FormatVersion: chainCapsuleFormat,
		Algorithm:     m.Algorithm,
		Root:          m.Root,
		Source:        m.Source,
		SrcSHA:        m.SrcSHA,
		ProjectionSHA: m.ProjectionSHA,
		EdgesSHA:      m.EdgesSHA,
		NodesSHA:      m.NodesSHA,
		EdgeCount:     m.EdgeCount,
		NodeCount:     m.NodeCount,
	}
	manifestBytes, err := json.MarshalIndent(cm, "", "  ")
	if err != nil {
		return err
	}
	manifestBytes = append(manifestBytes, '\n')

	store := core.NewContentBlobStore()
	layer := core.NewBaseCoWLayer(chainCapsuleBranch, store)
	layer.Author = chainCapsuleAuthor
	layer.Write("edges.tsv", edges)
	layer.Write("nodes.tsv", nodes)
	layer.Write("manifest.json", manifestBytes)

	capObj, err := core.ExportCoWToCapsule(outPath, []*core.CoWLayer{layer}, store)
	if err != nil {
		return err
	}
	capBytes, err := os.ReadFile(outPath)
	if err != nil {
		return err
	}
	return enc.Encode(chainCapsuleReceipt{
		Status:        "packed",
		Capsule:       outPath,
		CapsuleSHA:    sha256Hex(capBytes),
		RootMerkleHex: capObj.RootMerkleHex,
		FormatVersion: cm.FormatVersion,
		Algorithm:     cm.Algorithm,
		Root:          cm.Root,
		SrcSHA:        cm.SrcSHA,
		ProjectionSHA: cm.ProjectionSHA,
		EdgesSHA:      cm.EdgesSHA,
		NodesSHA:      cm.NodesSHA,
		EdgeCount:     cm.EdgeCount,
		NodeCount:     cm.NodeCount,
	})
}

func stripEdgeIDColumns(edges []byte) ([]byte, error) {
	if !bytes.HasSuffix(edges, []byte("\n")) {
		return nil, errors.New("edges.tsv 缺少末尾 LF")
	}
	lines := strings.Split(string(edges[:len(edges)-1]), "\n")
	if len(lines) < 2 {
		return nil, errors.New("edges.tsv 为空")
	}
	var out strings.Builder
	for i, line := range lines {
		cols := strings.Split(line, "\t")
		if len(cols) != 18 {
			return nil, fmt.Errorf("edges.tsv 第 %d 行列数为 %d，须为 18", i+1, len(cols))
		}
		if i == 0 && (cols[16] != "from_id" || cols[17] != "to_id") {
			return nil, errors.New("edges.tsv 表头缺少 from_id/to_id")
		}
		out.WriteString(strings.Join(cols[:16], "\t"))
		out.WriteByte('\n')
	}
	return []byte(out.String()), nil
}

func extractChainCapsuleFiles(capPath string) (core.PortableCapsule, []byte, []byte, []byte, error) {
	capObj, _, layers, err := core.ImportAndVerifyCapsule(capPath)
	if err != nil {
		return core.PortableCapsule{}, nil, nil, nil, err
	}
	if len(capObj.Branches) != 1 || capObj.Branches[0].Name != chainCapsuleBranch {
		return core.PortableCapsule{}, nil, nil, nil, errors.New("胶囊分支须唯一为 cosmos-chain")
	}
	ov := capObj.Branches[0].Overlay
	if len(ov) != 3 {
		return core.PortableCapsule{}, nil, nil, nil, fmt.Errorf("胶囊条目数为 %d，须严格为 3（edges.tsv/nodes.tsv/manifest.json）", len(ov))
	}
	layer := layers[chainCapsuleBranch]
	edges, _, ok1 := layer.Read("edges.tsv")
	nodes, _, ok2 := layer.Read("nodes.tsv")
	manifest, _, ok3 := layer.Read("manifest.json")
	if !ok1 || !ok2 || !ok3 {
		return core.PortableCapsule{}, nil, nil, nil, errors.New("胶囊缺少 edges.tsv、nodes.tsv 或 manifest.json")
	}
	return capObj, edges, nodes, manifest, nil
}

func verifyAndLoadChainCapsule(capPath string) (*chain.Table, chainCapsuleReceipt, error) {
	capBytes, err := os.ReadFile(capPath)
	if err != nil {
		return nil, chainCapsuleReceipt{}, err
	}
	capObj, edges, nodes, manifestRaw, err := extractChainCapsuleFiles(capPath)
	if err != nil {
		return nil, chainCapsuleReceipt{}, err
	}
	var cm chainCapsuleManifest
	if err := json.Unmarshal(manifestRaw, &cm); err != nil {
		return nil, chainCapsuleReceipt{}, fmt.Errorf("manifest.json 解析失败: %w", err)
	}
	if cm.FormatVersion != chainCapsuleFormat || cm.Algorithm != chain.Algorithm {
		return nil, chainCapsuleReceipt{}, errors.New("胶囊格式版或算法版不匹配")
	}
	if sha256Hex(edges) != cm.EdgesSHA || sha256Hex(nodes) != cm.NodesSHA {
		return nil, chainCapsuleReceipt{}, errors.New("edges.tsv 或 nodes.tsv 摘要与清单不符")
	}
	projection, err := stripEdgeIDColumns(edges)
	if err != nil {
		return nil, chainCapsuleReceipt{}, err
	}
	if sha256Hex(projection) != cm.ProjectionSHA {
		return nil, chainCapsuleReceipt{}, errors.New("收录投影摘要与清单不符")
	}
	t, err := chain.Load(projection)
	if err != nil {
		return nil, chainCapsuleReceipt{}, err
	}
	rebuiltEdges, rebuiltNodes := t.Tables()
	if !bytes.Equal(rebuiltEdges, edges) || !bytes.Equal(rebuiltNodes, nodes) {
		return nil, chainCapsuleReceipt{}, errors.New("双表重建结果与胶囊内容不一致")
	}
	m := t.Manifest()
	if m.EdgeCount != cm.EdgeCount || m.NodeCount != cm.NodeCount || m.Root != cm.Root {
		return nil, chainCapsuleReceipt{}, errors.New("清单行数或根步与重建结果不符")
	}
	rec := chainCapsuleReceipt{
		Status:        "verified",
		Capsule:       capPath,
		CapsuleSHA:    sha256Hex(capBytes),
		RootMerkleHex: capObj.RootMerkleHex,
		FormatVersion: cm.FormatVersion,
		Algorithm:     cm.Algorithm,
		Root:          cm.Root,
		SrcSHA:        cm.SrcSHA,
		ProjectionSHA: cm.ProjectionSHA,
		EdgesSHA:      cm.EdgesSHA,
		NodesSHA:      cm.NodesSHA,
		EdgeCount:     cm.EdgeCount,
		NodeCount:     cm.NodeCount,
	}
	return t, rec, nil
}

func runChainVerify(capPath string, enc *json.Encoder) error {
	_, rec, err := verifyAndLoadChainCapsule(capPath)
	if err != nil {
		return err
	}
	return enc.Encode(rec)
}

func loadChainSource(srcPath string) (*chain.Table, error) {
	if strings.HasSuffix(srcPath, ".xyz") {
		t, _, err := verifyAndLoadChainCapsule(srcPath)
		return t, err
	}
	raw, err := os.ReadFile(srcPath)
	if err != nil {
		return nil, err
	}
	return chain.Load(raw)
}
