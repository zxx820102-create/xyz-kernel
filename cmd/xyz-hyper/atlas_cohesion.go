package main

import (
	"math"
	"sort"
)

// atlasClusterHealth summarizes real structural cohesion for one module cluster
// in the living codebase atlas. All numbers are derived directly from parsed AST
// nodes and edges with zero hardcoded placeholders.
type atlasClusterHealth struct {
	Name          string  `json:"name"`
	Files         int     `json:"files"`
	Lines         int     `json:"lines"`
	InternalEdges int     `json:"internal_edges"`
	ExternalEdges int     `json:"external_edges"`
	IsolatedFiles int     `json:"isolated_files"`
	Cohesion      float64 `json:"cohesion"`
	Status        string  `json:"status"`
}

func classifyClusterStatus(c atlasClusterHealth) string {
	switch {
	case c.Files == 1 && c.ExternalEdges > 0:
		return "crystal"
	case c.Cohesion >= 0.50:
		return "crystal"
	case c.Cohesion >= 0.20:
		return "bridge"
	case c.ExternalEdges > 0 && c.Files <= 4:
		return "bridge"
	default:
		return "diffuse"
	}
}

func computeAtlasClusters(nodes []atlasNode, edges []atlasEdge) []atlasClusterHealth {
	nodeMod := make(map[string]string, len(nodes))
	byMod := make(map[string]*atlasClusterHealth)
	for _, n := range nodes {
		mod := n.Module
		if mod == "" {
			mod = "未分类"
		}
		nodeMod[n.ID] = mod
		c, ok := byMod[mod]
		if !ok {
			c = &atlasClusterHealth{Name: mod}
			byMod[mod] = c
		}
		c.Files++
		c.Lines += n.Lines
		if n.UpCount == 0 && n.DownCnt == 0 {
			c.IsolatedFiles++
		}
	}
	for _, e := range edges {
		fromMod, okFrom := nodeMod[e.From]
		toMod, okTo := nodeMod[e.To]
		if !okFrom || !okTo {
			continue
		}
		if fromMod == toMod {
			byMod[fromMod].InternalEdges++
			continue
		}
		byMod[fromMod].ExternalEdges++
		byMod[toMod].ExternalEdges++
	}
	out := make([]atlasClusterHealth, 0, len(byMod))
	for _, c := range byMod {
		total := c.InternalEdges + c.ExternalEdges
		if total > 0 {
			c.Cohesion = math.Round((float64(c.InternalEdges)/float64(total))*100) / 100
		}
		c.Status = classifyClusterStatus(*c)
		out = append(out, *c)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}
