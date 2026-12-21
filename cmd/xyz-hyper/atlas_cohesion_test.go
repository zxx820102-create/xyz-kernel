package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestComputeAtlasClustersCohesionAndStatus(t *testing.T) {
	nodes := []atlasNode{
		{ID: "hub.go", Module: "中枢", Lines: 100, UpCount: 2, DownCnt: 0},
		{ID: "a1.go", Module: "晶体群", Lines: 50, UpCount: 0, DownCnt: 2},
		{ID: "a2.go", Module: "晶体群", Lines: 60, UpCount: 1, DownCnt: 1},
		{ID: "a3.go", Module: "晶体群", Lines: 70, UpCount: 1, DownCnt: 0},
		{ID: "b1.go", Module: "桥梁群", Lines: 40, UpCount: 0, DownCnt: 2},
		{ID: "b2.go", Module: "桥梁群", Lines: 40, UpCount: 1, DownCnt: 1},
		{ID: "c1.go", Module: "松散群", Lines: 30, UpCount: 0, DownCnt: 1},
		{ID: "c2.go", Module: "松散群", Lines: 30, UpCount: 0, DownCnt: 0},
		{ID: "c3.go", Module: "松散群", Lines: 30, UpCount: 0, DownCnt: 0},
		{ID: "c4.go", Module: "松散群", Lines: 30, UpCount: 0, DownCnt: 0},
		{ID: "c5.go", Module: "松散群", Lines: 30, UpCount: 0, DownCnt: 0},
	}
	edges := []atlasEdge{
		{From: "a1.go", To: "a2.go"},
		{From: "a2.go", To: "a3.go"},
		{From: "a1.go", To: "hub.go"},
		{From: "b1.go", To: "b2.go"},
		{From: "b1.go", To: "hub.go"},
		{From: "b2.go", To: "a1.go"},
		{From: "c1.go", To: "hub.go"},
		{From: "missing.go", To: "hub.go"},
	}

	got := computeAtlasClusters(nodes, edges)
	byName := make(map[string]atlasClusterHealth, len(got))
	for _, c := range got {
		byName[c.Name] = c
	}

	if c := byName["中枢"]; c.Status != "crystal" || c.ExternalEdges != 3 || c.Files != 1 {
		t.Fatalf("unexpected hub cluster: %+v", c)
	}
	if c := byName["晶体群"]; c.Status != "crystal" || c.InternalEdges != 2 || c.ExternalEdges != 2 || c.Cohesion != 0.5 {
		t.Fatalf("unexpected crystal cluster: %+v", c)
	}
	if c := byName["桥梁群"]; c.Status != "bridge" || c.InternalEdges != 1 || c.ExternalEdges != 2 || c.Cohesion != 0.33 {
		t.Fatalf("unexpected bridge cluster: %+v", c)
	}
	if c := byName["松散群"]; c.Status != "diffuse" || c.IsolatedFiles != 4 || c.Cohesion != 0 {
		t.Fatalf("unexpected diffuse cluster: %+v", c)
	}
}

func TestComputeAtlasClustersEmptyAndUnclassified(t *testing.T) {
	if got := computeAtlasClusters(nil, nil); len(got) != 0 {
		t.Fatalf("expected empty clusters, got %+v", got)
	}
	nodes := []atlasNode{
		{ID: "x1.go", Module: "", Lines: 10, DownCnt: 1},
		{ID: "x2.go", Module: "小桥", Lines: 10, UpCount: 1},
	}
	edges := []atlasEdge{{From: "x1.go", To: "x2.go"}}
	got := computeAtlasClusters(nodes, edges)
	if len(got) != 2 {
		t.Fatalf("expected 2 clusters, got %+v", got)
	}
	if got[0].Name != "小桥" || got[1].Name != "未分类" {
		t.Fatalf("unexpected sorted cluster names: %+v", got)
	}
}

func TestGenerateLivingAtlasEmbedsClusters(t *testing.T) {
	dir := t.TempDir()
	src := "package sample\n\nfunc Alpha() {}\n"
	if err := os.WriteFile(filepath.Join(dir, "alpha_wish.go"), []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}
	outPath := filepath.Join(dir, "atlas.html")
	generateLivingAtlas(dir, outPath)
	raw, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read generated atlas: %v", err)
	}
	html := string(raw)
	if !strings.Contains(html, `"clusters":[`) || !strings.Contains(html, `"cohesion":`) {
		t.Fatalf("generated atlas missing clusters cohesion payload")
	}
}
