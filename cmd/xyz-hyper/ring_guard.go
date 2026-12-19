package main

import (
	"fmt"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

const xyzModulePrefix = "github.com/zxx820102-create/xyz-kernel/"

// hourglassRingOf maps every internal package to its Graded-DAG ring:
//
//	0 = Frozen Physics & Container Waist (0 internal imports allowed)
//	1 = Deterministic Storage & Causal Rulers (imports Ring 0 only)
//	2 = Federated Collaboration & Human Commons (imports Ring 0..1 only)
//	3 = Top-Level Hub & Self-Transcending Evolution Lab (imports Ring 0..2)
//	4 = Product & CLI Shells (cmd/xyz-memory restricted to Narrow Waist: Ring 0, 1, kernel)
func hourglassRingOf(pkg string) (int, bool) {
	switch pkg {
	case "kernel/gf256", "kernel/capsule", "kernel/ossec":
		return 0, true
	case "kernel/chain", "kernel/storage":
		return 1, true
	case "kernel/trispiral", "kernel/healing", "kernel/consensus":
		return 2, true
	case "kernel", "kernel/compass":
		return 3, true
	case "cmd/xyz-memory", "cmd/xyz-hyper":
		return 4, true
	default:
		return -1, false
	}
}

func ringImportAllowed(srcPkg, dstPkg string) (bool, string) {
	if srcPkg == dstPkg {
		return true, ""
	}
	if srcPkg == "cmd/xyz-memory" {
		if dstPkg == "kernel" || dstPkg == "kernel/chain" || dstPkg == "kernel/gf256" || dstPkg == "kernel/capsule" || dstPkg == "kernel/storage" {
			return true, ""
		}
		return false, "cmd/xyz-memory must stay on the Hourglass Narrow Waist (kernel, Ring 0, Ring 1 only)"
	}
	if srcPkg == "cmd/xyz-hyper" {
		if strings.HasPrefix(dstPkg, "kernel") {
			return true, ""
		}
		return false, "cmd/xyz-hyper must not import sibling cmd/ packages"
	}
	srcRing, okS := hourglassRingOf(srcPkg)
	dstRing, okD := hourglassRingOf(dstPkg)
	if !okS || !okD {
		return true, ""
	}
	if dstRing >= srcRing {
		return false, fmt.Sprintf("Hourglass Poset violation: Ring %d (%s) cannot import Ring %d (%s)", srcRing, srcPkg, dstRing, dstPkg)
	}
	return true, ""
}

// runHourglassRingGuard parses all non-test Go files under kernel/ and cmd/ and
// verifies that every internal import strictly obeys the 4-Ring Hourglass Poset.
func runHourglassRingGuard(repoRoot string) []doctorFinding {
	fset := token.NewFileSet()
	var findings []doctorFinding
	for _, sub := range []string{"kernel", "cmd"} {
		base := filepath.Join(repoRoot, sub)
		if _, err := os.Stat(base); err != nil {
			continue
		}
		_ = filepath.WalkDir(base, func(path string, e os.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if e.IsDir() {
				if e.Name() == "testdata" || e.Name() == "vendor" || e.Name() == ".git" {
					return filepath.SkipDir
				}
				return nil
			}
			if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return nil
			}
			relDir, err := filepath.Rel(repoRoot, filepath.Dir(path))
			if err != nil {
				return nil
			}
			srcPkg := filepath.ToSlash(relDir)
			f, err := parser.ParseFile(fset, path, nil, parser.ImportsOnly)
			if err != nil {
				return nil
			}
			relFile, _ := filepath.Rel(repoRoot, path)
			for _, imp := range f.Imports {
				unq, err := strconv.Unquote(imp.Path.Value)
				if err != nil || !strings.HasPrefix(unq, xyzModulePrefix) {
					continue
				}
				dstPkg := strings.TrimPrefix(unq, xyzModulePrefix)
				if ok, why := ringImportAllowed(srcPkg, dstPkg); !ok {
					findings = append(findings, doctorFinding{
						File:     filepath.ToSlash(relFile),
						Metric:   srcPkg + " -> " + dstPkg,
						Severity: "error",
						Advice:   why,
					})
				}
			}
			return nil
		})
	}
	sort.Slice(findings, func(i, j int) bool { return findings[i].File < findings[j].File })
	return findings
}

func runDoctorCLI(args []string) {
	findings := runCodeSelfDoctor("./kernel")
	if len(args) >= 3 && args[2] == "--all" {
		findings = append(findings, runCodeSelfDoctor("./cmd/xyz-hyper")...)
		findings = append(findings, runCodeSelfDoctor("./cmd/xyz-memory")...)
		findings = append(findings, runHourglassRingGuard(".")...)
	}
	fmt.Printf("XYZ SELF-DOCTOR: %d finding(s)\n", len(findings))
	for _, f := range findings {
		fmt.Printf("  [%s] %s (%s) -> %s\n", f.Severity, f.File, f.Metric, f.Advice)
	}
	if len(findings) > 0 {
		os.Exit(1)
	}
}
