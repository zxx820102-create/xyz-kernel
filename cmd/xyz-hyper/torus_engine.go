package main

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	core "github.com/zxx820102-create/xyz-kernel/kernel"
)

type darkMatterItem struct {
	File     string
	Line     int
	FuncName string
	CoverPct float64
	DarkPct  float64
}

// Both torus and domino must stop on unavailable evidence. Return from
// runTorusPulse first so deferred cleanup runs before the CLI exits.
func runToroidalEvolutionEngine(pkgDir string) {
	if err := runTorusPulse(pkgDir); err != nil {
		fmt.Fprintf(os.Stderr, "torus: status=unavailable | %v\n", err)
		os.Exit(1)
	}
}

func runTorusPulse(pkgDir string) error {
	t0 := time.Now()
	fmt.Printf("========================================================================\n")
	fmt.Printf("  XYZ TOROIDAL DOUBLE-SPIRAL EVOLUTION ENGINE (道 · 法 · 术 · 器)\n")
	fmt.Printf("========================================================================\n")

	// [道] Conservation & Symmetry Invariants
	encOK, _ := core.AuditEncryptionBoundary([]core.BoundaryAuditItem{
		{Artifact: "public.xyz", Class: core.PrivacyPublicOpen, IsEncrypted: false},
		{Artifact: "private.xyze", Class: core.PrivacyPersonalSecret, IsEncrypted: true},
		{Artifact: "pfs_udp", Class: core.PrivacyWireTransit, IsEncrypted: true, UsesPFS: true},
	})
	mutRep := core.AuditTestSuiteWithMutants([]core.MutantCase{
		{Name: "zipslip", Mutate: func() bool { _, e := core.SanitizeCapsulePath("../x"); return e == nil }},
		{Name: "collision", Mutate: func() bool {
			r1 := core.ComputeCapsuleRootV2([]core.CapsuleBranchMeta{{Name: "m", Author: "a", Overlay: map[string]string{"a": "H1", "b": "H2"}}})
			r2 := core.ComputeCapsuleRootV2([]core.CapsuleBranchMeta{{Name: "m", Author: "a", Overlay: map[string]string{"a=H1;b": "H2"}}})
			return r1 == r2
		}},
		{Name: "fuel_loop", Mutate: func() bool {
			_, e := core.ExecuteXYZLang(core.CompileXYZLang("PUSH 1\nJMP 0"), 15, nil)
			return e == nil
		}},
	})
	walls := core.DefaultNestedLimitConeTensor().AuditImpossibilityWalls()
	fmt.Printf("[道 · 守恒律] EncBoundary=%v | MutantKill=%.0f%% | ImpossibilityWallsViolated=%d\n",
		encOK, mutRep.KillRate*100, len(walls))

	// [法] Least Action (12D NSGA-II Pareto + Limit-Cone Top Gap)
	tmp, err := os.MkdirTemp("", "xyz-torus-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	cal, err := core.ProbeHostHardwareLive(filepath.Join(tmp, "cal"))
	if err != nil {
		return fmt.Errorf("host calibration: %w", err)
	}
	evo := core.RunNSGA2Evolution(cal, 100000, 30, 15, 42)
	ranked := core.DefaultNestedLimitConeTensor().RankByLargestGap()
	topGap := "none"
	if len(ranked) > 1 {
		topGap = fmt.Sprintf("%s (gap=%.2f)", ranked[1].Name, ranked[1].Log10Gap)
	}
	fmt.Printf("[法 · 最小作用] 12D_NSGA2=%.1fus (Knee=%s) | TopPhysicalGap=%s\n",
		evo.FinalBestLatUS, evo.EvolvedKnee.Knob.Name, topGap)

	// [术] Measure the requested package, not its descendants.
	totalCov, darkItems, err := torusCoverage(pkgDir, filepath.Join(tmp, "torus.cov"))
	if err != nil {
		return fmt.Errorf("TotalCoverage=unavailable | %w", err)
	}
	sort.Slice(darkItems, func(i, j int) bool { return darkItems[i].CoverPct < darkItems[j].CoverPct })
	fmt.Printf("[术 · 暗物质显影] TotalCoverage=%s | Neglected(<75%%)=%d funcs | ZeroCover(0%%)=%d\n",
		totalCov, len(darkItems), countZeroCover(darkItems))
	lim := 5
	if len(darkItems) < lim {
		lim = len(darkItems)
	}
	for i := 0; i < lim; i++ {
		d := darkItems[i]
		fmt.Printf("   -> DARK-MATTER #%d: %s:%d %s (covered=%.1f%%, dark=%.1f%%)\n",
			i+1, d.File, d.Line, d.FuncName, d.CoverPct, d.DarkPct)
	}

	// [器] Toroidal Pulse Summary
	hy, err := core.RunCodebaseHygieneAudit(pkgDir)
	if err != nil {
		return fmt.Errorf("hygiene: %w", err)
	}
	fmt.Printf("[器 · 环面脉搏] 7_Modules=%d_Go_Files | MergeDebt=%d | CycleTime=%v\n",
		hy.TotalGoFiles, len(hy.MergeHints), time.Since(t0))
	fmt.Printf("========================================================================\n")
	return nil
}

func torusCoverage(pkgDir, profile string) (string, []darkMatterItem, error) {
	abs, err := filepath.Abs(profile)
	if err != nil {
		return "", nil, err
	}
	test := exec.Command("go", "test", "-count=1", "-coverprofile="+abs, ".")
	test.Dir = pkgDir
	if err := test.Run(); err != nil {
		return "", nil, fmt.Errorf("go test in %s: %w", pkgDir, err)
	}
	report := exec.Command("go", "tool", "cover", "-func="+abs)
	report.Dir = pkgDir
	out, err := report.Output()
	if err != nil {
		return "", nil, fmt.Errorf("go tool cover: %w", err)
	}
	return parseTorusCoverage(string(out))
}

func parseTorusCoverage(raw string) (string, []darkMatterItem, error) {
	var items []darkMatterItem
	total := ""
	rows := 0
	sc := bufio.NewScanner(strings.NewReader(raw))
	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		if len(fields) != 3 || total != "" {
			return "", nil, fmt.Errorf("invalid coverage row")
		}
		value, ok := strings.CutSuffix(fields[2], "%")
		pct, err := strconv.ParseFloat(value, 64)
		if !ok || err != nil || !(pct >= 0 && pct <= 100) {
			return "", nil, fmt.Errorf("invalid coverage percentage")
		}
		if fields[0] == "total:" {
			total = fields[2]
			continue
		}
		loc := strings.TrimSuffix(fields[0], ":")
		split := strings.LastIndexByte(loc, ':')
		if split <= 0 {
			return "", nil, fmt.Errorf("invalid coverage location")
		}
		line, err := strconv.Atoi(loc[split+1:])
		if err != nil || line < 1 {
			return "", nil, fmt.Errorf("invalid coverage line")
		}
		rows++
		if pct < 75 {
			items = append(items, darkMatterItem{File: filepath.Base(fields[0][:split]), Line: line, FuncName: fields[1], CoverPct: pct, DarkPct: 100 - pct})
		}
	}
	if err := sc.Err(); err != nil {
		return "", nil, err
	}
	if rows == 0 || total == "" {
		return "", nil, fmt.Errorf("missing function coverage or total")
	}
	return total, items, nil
}

func countZeroCover(items []darkMatterItem) int {
	n := 0
	for _, it := range items {
		if it.CoverPct == 0.0 {
			n++
		}
	}
	return n
}
