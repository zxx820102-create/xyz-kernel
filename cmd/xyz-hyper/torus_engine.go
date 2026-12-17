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

// runToroidalEvolutionEngine executes the complete 4-layer Cosmic Evolution Loop (道 · 法 · 术 · 器):
//   - 道 (Conservation):     Hard safety, encryption boundary, collision-free .xyz v2, 100% mutant kill
//   - 法 (Least Action):     12D NSGA-II Pareto frontier + Nested Limit-Cone largest-gap targeting
//   - 术 (Dark-Matter Scan): Runs real `go test -coverprofile` and ranks the EXACT lowest-coverage
//     functions line-by-line so NO neglected line can ever hide!
//   - 器 (Toroidal Receipt): Combines all 5 spectra + dark-matter targets into one actionable pulse.
func runToroidalEvolutionEngine(pkgDir string) {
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
	tmp, _ := os.MkdirTemp("", "xyz-torus-*")
	defer os.RemoveAll(tmp)
	cal, _ := core.ProbeHostHardwareLive(filepath.Join(tmp, "cal"))
	evo := core.RunNSGA2Evolution(cal, 100000, 30, 15, 42)
	ranked := core.DefaultNestedLimitConeTensor().RankByLargestGap()
	topGap := "none"
	if len(ranked) > 1 {
		topGap = fmt.Sprintf("%s (gap=%.2f)", ranked[1].Name, ranked[1].Log10Gap)
	}
	fmt.Printf("[法 · 最小作用] 12D_NSGA2=%.1fus (Knee=%s) | TopPhysicalGap=%s\n",
		evo.FinalBestLatUS, evo.EvolvedKnee.Knob.Name, topGap)

	// [术] Dark-Matter Line-by-Line Coverage Scanner (exposes every neglected corner automatically!)
	covFile := filepath.Join(tmp, "torus.cov")
	cmdTest := exec.Command("go", "test", "-coverprofile="+covFile, "./kernel")
	cmdTest.Dir = pkgDir
	_ = cmdTest.Run()

	var darkItems []darkMatterItem
	totalCov := "unknown"
	if out, err := exec.Command("go", "tool", "cover", "-func="+covFile).Output(); err == nil {
		sc := bufio.NewScanner(strings.NewReader(string(out)))
		for sc.Scan() {
			fields := strings.Fields(sc.Text())
			if len(fields) < 3 {
				continue
			}
			if fields[0] == "total:" {
				totalCov = fields[len(fields)-1]
				continue
			}
			pctStr := strings.TrimSuffix(fields[len(fields)-1], "%")
			pct, err := strconv.ParseFloat(pctStr, 64)
			if err != nil {
				continue
			}
			if pct < 75.0 {
				loc := strings.Split(fields[0], ":")
				fName := filepath.Base(loc[0])
				ln := 0
				if len(loc) > 1 {
					ln, _ = strconv.Atoi(loc[1])
				}
				darkItems = append(darkItems, darkMatterItem{
					File:     fName,
					Line:     ln,
					FuncName: fields[1],
					CoverPct: pct,
					DarkPct:  100.0 - pct,
				})
			}
		}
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
	hy, _ := core.RunCodebaseHygieneAudit(pkgDir)
	fmt.Printf("[器 · 环面脉搏] 7_Modules=%d_Go_Files | MergeDebt=%d | CycleTime=%v\n",
		hy.TotalGoFiles, len(hy.MergeHints), time.Since(t0))
	fmt.Printf("========================================================================\n")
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
