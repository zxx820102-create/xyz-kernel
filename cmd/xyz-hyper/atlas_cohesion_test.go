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

// 分界线测试：每个阈值各取线两侧的值。改坏任一阈值（0.50、0.20、≤4 文件、单文件枢纽）都会红。
func TestClassifyClusterStatusBoundaries(t *testing.T) {
	cases := []struct {
		name string
		c    atlasClusterHealth
		want string
	}{
		{"内聚恰好 0.50 算紧实", atlasClusterHealth{Files: 3, InternalEdges: 1, ExternalEdges: 1, Cohesion: 0.50}, "crystal"},
		{"内聚 0.49 算桥梁", atlasClusterHealth{Files: 3, InternalEdges: 1, ExternalEdges: 1, Cohesion: 0.49}, "bridge"},
		{"内聚恰好 0.20 算桥梁", atlasClusterHealth{Files: 9, InternalEdges: 1, ExternalEdges: 4, Cohesion: 0.20}, "bridge"},
		{"内聚 0.19、5 个文件算待收束", atlasClusterHealth{Files: 5, InternalEdges: 1, ExternalEdges: 5, Cohesion: 0.19}, "diffuse"},
		{"内聚 0.10、4 个文件有外边算桥梁", atlasClusterHealth{Files: 4, InternalEdges: 1, ExternalEdges: 9, Cohesion: 0.10}, "bridge"},
		{"内聚 0.10、2 个文件有外边算桥梁", atlasClusterHealth{Files: 2, InternalEdges: 1, ExternalEdges: 9, Cohesion: 0.10}, "bridge"},
		{"内聚 0、5 个文件有外边算待收束", atlasClusterHealth{Files: 5, ExternalEdges: 3}, "diffuse"},
		{"4 个文件但没有外边算待收束", atlasClusterHealth{Files: 4}, "diffuse"},
		{"单文件有外边算紧实", atlasClusterHealth{Files: 1, ExternalEdges: 2}, "crystal"},
		{"单文件没有外边算待收束", atlasClusterHealth{Files: 1}, "diffuse"},
		{"两个文件、内聚 0 且有外边算桥梁", atlasClusterHealth{Files: 2, ExternalEdges: 1}, "bridge"},
	}
	for _, tc := range cases {
		if got := classifyClusterStatus(tc.c); got != tc.want {
			t.Errorf("%s: got %s want %s (%+v)", tc.name, got, tc.want, tc.c)
		}
	}
}

// 走完整条 computeAtlasClusters：内聚落在 0.2–0.3 的多文件群，和 ≤4 文件、内聚 <0.2 但有外边的小群，都应是桥梁。
func TestComputeAtlasClustersBridgeBoundaries(t *testing.T) {
	nodes := []atlasNode{
		{ID: "hub.go", Module: "中枢"},
		{ID: "m1.go", Module: "中间群"}, {ID: "m2.go", Module: "中间群"},
		{ID: "m3.go", Module: "中间群"}, {ID: "m4.go", Module: "中间群"},
		{ID: "m5.go", Module: "中间群"}, {ID: "m6.go", Module: "中间群"},
		{ID: "s1.go", Module: "小群"}, {ID: "s2.go", Module: "小群"},
		{ID: "l1.go", Module: "大散群"}, {ID: "l2.go", Module: "大散群"},
		{ID: "l3.go", Module: "大散群"}, {ID: "l4.go", Module: "大散群"},
		{ID: "l5.go", Module: "大散群"},
	}
	edges := []atlasEdge{
		// 中间群：群内 1、跨群 4 → 0.20
		{From: "m1.go", To: "m2.go"},
		{From: "m1.go", To: "hub.go"}, {From: "m2.go", To: "hub.go"},
		{From: "m3.go", To: "hub.go"}, {From: "m4.go", To: "hub.go"},
		// 小群：群内 1、跨群 6 → 0.14，2 个文件有外边
		{From: "s1.go", To: "s2.go"},
		{From: "s1.go", To: "hub.go"}, {From: "s1.go", To: "hub.go"}, {From: "s1.go", To: "hub.go"},
		{From: "s2.go", To: "hub.go"}, {From: "s2.go", To: "hub.go"}, {From: "s2.go", To: "hub.go"},
		// 大散群：5 个文件，群内 1、跨群 6 → 0.14
		{From: "l1.go", To: "l2.go"},
		{From: "l1.go", To: "hub.go"}, {From: "l1.go", To: "hub.go"}, {From: "l1.go", To: "hub.go"},
		{From: "l2.go", To: "hub.go"}, {From: "l3.go", To: "hub.go"}, {From: "l4.go", To: "hub.go"},
	}
	byName := map[string]atlasClusterHealth{}
	for _, c := range computeAtlasClusters(nodes, edges) {
		byName[c.Name] = c
	}
	if c := byName["中间群"]; c.Cohesion != 0.20 || c.Status != "bridge" {
		t.Fatalf("中间群 want 0.20/bridge: %+v", c)
	}
	if c := byName["小群"]; c.Files != 2 || c.Cohesion >= 0.20 || c.ExternalEdges == 0 || c.Status != "bridge" {
		t.Fatalf("小群 want <0.20 有外边/bridge: %+v", c)
	}
	if c := byName["大散群"]; c.Files != 5 || c.Cohesion >= 0.20 || c.Cohesion <= 0 || c.Status != "diffuse" {
		t.Fatalf("大散群 want 0<内聚<0.20/diffuse: %+v", c)
	}
}

// 页面说了「启发式」就要真带上：生成的页里要有规则说明，提示栏和检查器都用到它。
func TestGenerateLivingAtlasStatesHeuristic(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "alpha_wish.go"), []byte("package sample\n\nfunc Alpha() {}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	outPath := filepath.Join(dir, "atlas.html")
	generateLivingAtlas(dir, outPath)
	raw, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatal(err)
	}
	html := string(raw)
	if !strings.Contains(html, "启发式") || strings.Count(html, "RULE_NOTE") < 3 {
		t.Fatalf("generated atlas should state the cohesion rule as a heuristic and use it in legend and inspector")
	}
}
