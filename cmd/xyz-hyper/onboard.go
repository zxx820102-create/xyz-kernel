package main

import (
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// TaskItem mirrors an entry in TASKS.json for machine-readable agent claiming.
type TaskItem struct {
	ID        string   `json:"id"`
	Track     string   `json:"track"`
	Level     string   `json:"level"`
	Status    string   `json:"status"`
	Title     string   `json:"title"`
	Files     []string `json:"files"`
	VerifyCmd string   `json:"verify_cmd"`
}

// OnboardReport is a live, machine-computed repository health and orientation snapshot
// designed for any human contributor or AI coding harness (Claude, Codex, Gemini, Cursor, etc.).
type OnboardReport struct {
	GoVersion           string          `json:"go_version"`
	Platform            string          `json:"platform"`
	ZeroExternalDeps    bool            `json:"zero_external_deps"`
	KernelGoFiles       int             `json:"kernel_go_files"`
	KernelTestFiles     int             `json:"kernel_test_files"`
	KernelExportedFuncs int             `json:"kernel_exported_funcs"`
	CmdGoFiles          int             `json:"cmd_go_files"`
	CmdTestFiles        int             `json:"cmd_test_files"`
	DoctorFindings      int             `json:"doctor_findings"`
	CLIHotspots         int             `json:"cli_hotspots"`
	OpenTasks           []TaskItem      `json:"open_tasks"`
	HarnessEntrypoints  map[string]bool `json:"harness_entrypoints"`
	Verifiers           map[string]bool `json:"verifiers"`
	Healthy             bool            `json:"healthy"`
	QuickCommands       []string        `json:"quick_commands"`
	TaskCatalogPath     string          `json:"task_catalog_path"`
}

func loadOpenTasks(path string) []TaskItem {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var doc struct {
		Tasks []TaskItem `json:"tasks"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil
	}
	var open []TaskItem
	for _, t := range doc.Tasks {
		if t.Status == "open" {
			open = append(open, t)
		}
	}
	return open
}

// CheckZeroExternalDeps parses go.mod and returns true iff there are zero require directives.
func CheckZeroExternalDeps(goModPath string) (bool, error) {
	raw, err := os.ReadFile(goModPath)
	if err != nil {
		return false, err
	}
	for _, line := range strings.Split(string(raw), "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "//") {
			continue
		}
		if isRequireDirective(trimmed) {
			return false, nil
		}
	}
	return true, nil
}

// isRequireDirective reports whether a trimmed go.mod line starts a require directive.
// Go accepts any whitespace (space or tab) after "require" and "require(" with no gap.
func isRequireDirective(trimmed string) bool {
	if !strings.HasPrefix(trimmed, "require") {
		return false
	}
	rest := trimmed[len("require"):]
	return rest == "" || rest[0] == '(' || rest[0] == ' ' || rest[0] == '\t'
}

func scanGoDirCounts(dir string) (srcFiles, testFiles, exportedFuncs int) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return 0, 0, 0
	}
	fset := token.NewFileSet()
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".go") {
			continue
		}
		if strings.HasSuffix(e.Name(), "_test.go") {
			testFiles++
			continue
		}
		srcFiles++
		f, err := parser.ParseFile(fset, filepath.Join(dir, e.Name()), nil, 0)
		if err != nil {
			continue
		}
		for _, d := range f.Decls {
			if fd, ok := d.(*ast.FuncDecl); ok && fd.Name.IsExported() {
				exportedFuncs++
			}
		}
	}
	return srcFiles, testFiles, exportedFuncs
}

func fileExists(path string) bool {
	st, err := os.Stat(path)
	return err == nil && !st.IsDir()
}

// BuildOnboardReport computes live repository truth from disk with zero static hardcoding.
func BuildOnboardReport(repoRoot string) OnboardReport {
	zeroDeps, _ := CheckZeroExternalDeps(filepath.Join(repoRoot, "go.mod"))
	kSrc, kTest, kExported := scanGoDirCounts(filepath.Join(repoRoot, "kernel"))
	cSrc, cTest, _ := scanGoDirCounts(filepath.Join(repoRoot, "cmd", "xyz-hyper"))
	findings := runCodeSelfDoctor(filepath.Join(repoRoot, "kernel"))
	cliHotspots := runCodeSelfDoctor(filepath.Join(repoRoot, "cmd", "xyz-hyper"))
	openTasks := loadOpenTasks(filepath.Join(repoRoot, "TASKS.json"))

	harnesses := map[string]bool{
		"AGENTS.md":                       fileExists(filepath.Join(repoRoot, "AGENTS.md")),
		"CLAUDE.md":                       fileExists(filepath.Join(repoRoot, "CLAUDE.md")),
		"GEMINI.md":                       fileExists(filepath.Join(repoRoot, "GEMINI.md")),
		"llms.txt":                        fileExists(filepath.Join(repoRoot, "llms.txt")),
		"TASKS.json":                      fileExists(filepath.Join(repoRoot, "TASKS.json")),
		".github/copilot-instructions.md": fileExists(filepath.Join(repoRoot, ".github", "copilot-instructions.md")),
		"docs/GOOD-FIRST-TASKS.md":        fileExists(filepath.Join(repoRoot, "docs", "GOOD-FIRST-TASKS.md")),
	}
	verifiers := map[string]bool{
		"python": fileExists(filepath.Join(repoRoot, "verifiers", "python", "verify_xyz_v2.py")),
		"rust":   fileExists(filepath.Join(repoRoot, "verifiers", "rust", "verify_xyz_v2.rs")),
		"web":    fileExists(filepath.Join(repoRoot, "verifiers", "web", "xyz-browser-verifier.html")),
	}

	allHarnesses := true
	for _, ok := range verifiers {
		if !ok {
			allHarnesses = false
		}
	}
	for _, ok := range harnesses {
		if !ok {
			allHarnesses = false
		}
	}

	return OnboardReport{
		GoVersion:           runtime.Version(),
		Platform:            runtime.GOOS + "/" + runtime.GOARCH,
		ZeroExternalDeps:    zeroDeps,
		KernelGoFiles:       kSrc,
		KernelTestFiles:     kTest,
		KernelExportedFuncs: kExported,
		CmdGoFiles:          cSrc,
		CmdTestFiles:        cTest,
		DoctorFindings:      len(findings),
		CLIHotspots:         len(cliHotspots),
		OpenTasks:           openTasks,
		HarnessEntrypoints:  harnesses,
		Verifiers:           verifiers,
		Healthy:             zeroDeps && len(findings) == 0 && allHarnesses && kSrc > 0 && cSrc > 0 && len(cliHotspots) == 0,
		TaskCatalogPath:     "TASKS.json",
		QuickCommands: []string{
			"make worktree TASK=A1",
			"go run ./cmd/xyz-hyper sig <keyword>",
			"make gate",
			"make verify-all",
		},
	}
}

func runOnboard(repoRoot string, asJSON bool) {
	rep := BuildOnboardReport(repoRoot)
	if asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(rep)
		if !rep.Healthy {
			os.Exit(1)
		}
		return
	}
	status := "HEALTHY"
	if !rep.Healthy {
		status = "NEEDS-ATTENTION"
	}
	fmt.Printf("XYZ-KERNEL LIVE ONBOARD [%s] | %s (%s)\n", status, rep.GoVersion, rep.Platform)
	fmt.Printf("  Deps     : zero_external_deps=%v (Go stdlib only)\n", rep.ZeroExternalDeps)
	fmt.Printf("  Kernel (top level counts) : %d src files | %d test files | %d exported funcs | doctor=%d finding(s)\n",
		rep.KernelGoFiles, rep.KernelTestFiles, rep.KernelExportedFuncs, rep.DoctorFindings)
	fmt.Printf("  CLI (top level counts) : %d src files | %d test files | refactor_hotspots=%d (run 'doctor --all')\n",
		rep.CmdGoFiles, rep.CmdTestFiles, rep.CLIHotspots)
	fmt.Printf("  Verifier files present (not tested): python=%v rust=%v web=%v\n",
		rep.Verifiers["python"], rep.Verifiers["rust"], rep.Verifiers["web"])
	fmt.Printf("  Tasks    : %d open in %s (next: ", len(rep.OpenTasks), rep.TaskCatalogPath)
	for i, t := range rep.OpenTasks {
		if i >= 3 {
			break
		}
		if i > 0 {
			fmt.Print(", ")
		}
		fmt.Printf("%s[%s]", t.ID, t.Track)
	}
	fmt.Printf(")\n")
	fmt.Printf("  Commands : %s\n", strings.Join(rep.QuickCommands, "  |  "))
	if !rep.Healthy {
		os.Exit(1)
	}
}
