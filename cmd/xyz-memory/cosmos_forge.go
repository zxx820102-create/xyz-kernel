package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	core "github.com/zxx820102-create/xyz-kernel/kernel"
	"github.com/zxx820102-create/xyz-kernel/kernel/chain"
)

const chainTSVHeader = "seg\tkey\tfrom\tto\twhat\thow\tmya\tscale\tpage\trevid\tgrade\t机械核\t非作者判\t判词理由\t收否\t原句"

// normalizeSimpleCausalInput accepts either canonical 16-column TSV (starting with "seg\tkey\t")
// or human-friendly lines "Cause -> Effect | Mechanism | Source" (also supporting "→").
func normalizeSimpleCausalInput(raw string) ([]byte, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, errors.New("causal input is empty")
	}
	if strings.HasPrefix(trimmed, "seg\tkey\t") {
		return []byte(trimmed + "\n"), nil
	}
	var b strings.Builder
	b.WriteString(chainTSVHeader)
	b.WriteByte('\n')
	count := 0
	for _, line := range strings.Split(trimmed, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		sep := "->"
		if !strings.Contains(line, sep) {
			sep = "→"
		}
		parts := strings.SplitN(line, sep, 2)
		if len(parts) != 2 {
			return nil, fmt.Errorf("line must use 'Cause -> Effect': %q", line)
		}
		from := sanitizeTSVCell(parts[0])
		rest := strings.Split(parts[1], "|")
		to := sanitizeTSVCell(rest[0])
		if from == "" || to == "" {
			return nil, errors.New("cause and effect must be non-empty")
		}
		how := "因果传导"
		if len(rest) >= 2 && strings.TrimSpace(rest[1]) != "" {
			how = sanitizeTSVCell(rest[1])
		}
		src := "Community"
		if len(rest) >= 3 && strings.TrimSpace(rest[2]) != "" {
			src = sanitizeTSVCell(rest[2])
		}
		count++
		key := fmt.Sprintf("Z0-%d", count)
		fmt.Fprintf(&b, "Z0\t%s\t%s\t%s\t传导\t%s\t0\t学科卡带\t%s\t1\t原句直说\t核\t撑\t人工录入\t收\t\"%s -> %s\"\n",
			key, from, to, how, src, from, to)
	}
	if count == 0 {
		return nil, errors.New("no causal edges found")
	}
	return []byte(b.String()), nil
}

func sanitizeTSVCell(s string) string {
	s = strings.ReplaceAll(s, "\t", " ")
	s = strings.ReplaceAll(s, "\r", " ")
	return strings.TrimSpace(s)
}

// forgeCausalCartridge compiles causal TSV or arrow lines into a canonical ADR 0005 .xyz v2.0 capsule.
func forgeCausalCartridge(rawInput string) ([]byte, error) {
	tsvBytes, err := normalizeSimpleCausalInput(rawInput)
	if err != nil {
		return nil, err
	}
	tbl, err := chain.Load(tsvBytes)
	if err != nil {
		return nil, err
	}
	edges, nodes := tbl.Tables()
	m := tbl.Manifest()
	cm := cosmosManifest{
		FormatVersion: "xyz-chain-v1", Algorithm: m.Algorithm, Root: m.Root,
		SrcSHA: m.SrcSHA, ProjectionSHA: m.ProjectionSHA,
		EdgesSHA: m.EdgesSHA, NodesSHA: m.NodesSHA,
		EdgeCount: m.EdgeCount, NodeCount: m.NodeCount,
	}
	mRaw, _ := json.MarshalIndent(cm, "", "  ")
	store := core.NewContentBlobStore()
	layer := core.NewBaseCoWLayer("cosmos-chain", store)
	layer.Author = "xyz-studio-forge"
	layer.Write("edges.tsv", edges)
	layer.Write("nodes.tsv", nodes)
	layer.Write("manifest.json", append(mRaw, '\n'))

	tmpDir, err := os.MkdirTemp("", "xyz-forge-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmpDir)
	outPath := filepath.Join(tmpDir, "forged.xyz")
	if _, err := core.ExportCoWToCapsule(outPath, []*core.CoWLayer{layer}, store); err != nil {
		return nil, err
	}
	return os.ReadFile(outPath)
}

func handleStudioCosmosPack(dir, token string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		writeStudioSecurityHeaders(w)
		if r.Method != http.MethodPost || !studioAuthed(r, token) {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		var req struct {
			Name     string `json:"name"`
			Content  string `json:"content"`
			Download bool   `json:"download"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxStudioImport)).Decode(&req); err != nil {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		stem, err := sanitizeCartridgeStem(req.Name)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		capBytes, err := forgeCausalCartridge(req.Content)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		summary, err := installVerifiedCartridge(dir, stem, capBytes)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if req.Download {
			w.Header().Set("Content-Type", "application/octet-stream")
			w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s.xyz"`, stem))
			_, _ = w.Write(capBytes)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(summary)
	}
}
