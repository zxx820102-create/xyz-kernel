package main

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/zxx820102-create/xyz-kernel/kernel/chain"
)

// GateResult summarizes the fail-closed mechanical guardrails that prevent any human
// or AI agent from accidentally degrading xyz-kernel.
type GateResult struct {
	ZeroExternalDeps bool
	DoctorFindings   []doctorFinding
	PrivacyLeaks     []string
	MissingFiles     []string
	// ClaimProblems lists numbers and promotional phrases that have no row (or no source)
	// in docs/claims.tsv, and new cartridge rows claiming a review verdict.
	ClaimProblems []string
}

// Passed returns true iff every single mechanical invariant holds with zero violations.
func (g GateResult) Passed() bool {
	return g.ZeroExternalDeps && len(g.DoctorFindings) == 0 && len(g.PrivacyLeaks) == 0 && len(g.MissingFiles) == 0 && len(g.ClaimProblems) == 0
}

// forbiddenLeakTokens lists high-confidence host path & credential prefixes that must
// never appear in universal repository source or documentation.
// Tokens are assembled at runtime so this source file never triggers itself.
var forbiddenLeakTokens = []string{
	"/" + "Users" + "/",
	"/" + "Volumes" + "/",
	"BEGIN " + "PRIVATE KEY",
	"BEGIN RSA " + "PRIVATE KEY",
	"BEGIN OPENSSH " + "PRIVATE KEY",
	"ghp" + "_",
	"github_pat" + "_",
	"/" + "home" + "/",
	"C:" + `\` + "Users",
}

func isAuditableTextFile(name string) bool {
	ext := strings.ToLower(filepath.Ext(name))
	switch ext {
	case ".go", ".md", ".yml", ".yaml", ".py", ".rs", ".html", ".txt", ".json", ".sh":
		return true
	}
	return name == "Makefile" || name == ".gitignore" || name == ".editorconfig"
}

// CheckRepoPrivacyLeaks walks repoRoot and flags any leaked host paths or secret keys.
func CheckRepoPrivacyLeaks(repoRoot string) ([]string, error) {
	var leaks []string
	err := filepath.WalkDir(repoRoot, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		base := d.Name()
		if d.IsDir() {
			if base == ".git" || base == "bin" || base == "node_modules" {
				return filepath.SkipDir
			}
			return nil
		}
		if !isAuditableTextFile(base) {
			return nil
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(repoRoot, path)
		for lineNo, line := range strings.Split(string(raw), "\n") {
			for _, tok := range forbiddenLeakTokens {
				if strings.Contains(line, tok) {
					leaks = append(leaks, fmt.Sprintf("%s:%d contains forbidden token %q", rel, lineNo+1, tok))
				}
			}
		}
		return nil
	})
	return leaks, err
}

// A verdict is a claim of independent review. Preserve historical decisions
// and reserve column 13 of each new cartridge row for the reviewer.
func checkCartridgeVerdicts(added []gateLine) []string {
	var problems []string
	for _, l := range added {
		if !strings.HasPrefix(l.file, "examples/cartridges/") || !strings.HasSuffix(l.file, ".tsv") {
			continue
		}
		if l.line == 1 && l.text == chain.Header {
			continue
		}
		cols := strings.SplitN(l.text, "\t", 14)
		if len(cols) >= 13 && cols[12] != "" {
			problems = append(problems, fmt.Sprintf("%s:%d: 第 13 列「非作者判」须留空，判词由非作者在复核时填写", l.file, l.line))
		}
	}
	return problems
}

// RunHardGate executes the mechanical anti-regression checks on repoRoot.
func RunHardGate(repoRoot string) (GateResult, error) {
	zeroDeps, err := CheckZeroExternalDeps(filepath.Join(repoRoot, "go.mod"))
	if err != nil {
		return GateResult{}, err
	}
	findings := runCodeSelfDoctor(filepath.Join(repoRoot, "kernel"))
	findings = append(findings, runCodeSelfDoctor(filepath.Join(repoRoot, "cmd", "xyz-hyper"))...)
	leaks, err := CheckRepoPrivacyLeaks(repoRoot)
	if err != nil {
		return GateResult{}, err
	}

	required := []string{
		"AGENTS.md",
		"CLAUDE.md",
		"GEMINI.md",
		"llms.txt",
		"TASKS.json",
		".github/copilot-instructions.md",
		"docs/GOOD-FIRST-TASKS.md",
		"docs/CONTRIBUTE-BY-ROLE.md",
		"verifiers/python/verify_xyz_v2.py",
		"verifiers/rust/verify_xyz_v2.rs",
		"verifiers/web/xyz-browser-verifier.html",
	}
	var missing []string
	for _, rel := range required {
		if !fileExists(filepath.Join(repoRoot, rel)) {
			missing = append(missing, rel)
		}
	}
	if fileExists(filepath.Join(repoRoot, "TASKS.json")) {
		if raw, rErr := os.ReadFile(filepath.Join(repoRoot, "TASKS.json")); rErr == nil {
			var doc struct {
				Schema string     `json:"schema"`
				Tasks  []TaskItem `json:"tasks"`
			}
			if jErr := json.Unmarshal(raw, &doc); jErr != nil || doc.Schema == "" || len(doc.Tasks) == 0 {
				missing = append(missing, "TASKS.json (invalid JSON or empty tasks)")
			}
		}
	}

	missing = append(missing, CheckDocBrokenLinks(repoRoot)...)

	claimProblems, err := CheckClaims(repoRoot)
	if err != nil {
		return GateResult{}, err
	}

	return GateResult{
		ClaimProblems:    claimProblems,
		ZeroExternalDeps: zeroDeps,
		DoctorFindings:   findings,
		PrivacyLeaks:     leaks,
		MissingFiles:     missing,
	}, nil
}

func runGateCLI(repoRoot string) {
	res, err := RunHardGate(repoRoot)
	if err != nil {
		fmt.Fprintf(os.Stderr, "XYZ HARD GATE ERROR: %v\n", err)
		os.Exit(1)
	}
	if !res.Passed() {
		fmt.Fprintf(os.Stderr, "XYZ HARD GATE FAILED:\n")
		if !res.ZeroExternalDeps {
			fmt.Fprintf(os.Stderr, "  [FAIL] go.mod contains external third-party dependencies\n")
		}
		for _, f := range res.DoctorFindings {
			fmt.Fprintf(os.Stderr, "  [FAIL] doctor: %s (%s) -> %s\n", f.File, f.Metric, f.Advice)
		}
		for _, l := range res.PrivacyLeaks {
			fmt.Fprintf(os.Stderr, "  [FAIL] leak: %s\n", l)
		}
		for _, m := range res.MissingFiles {
			fmt.Fprintf(os.Stderr, "  [FAIL] missing required file: %s\n", m)
		}
		for _, c := range res.ClaimProblems {
			fmt.Fprintf(os.Stderr, "  [FAIL] claims: %s\n", c)
		}
		os.Exit(1)
	}
	scope := "new cartridge verdicts blank"
	if isSourceArchive(repoRoot) {
		scope = "source archive without Git history, skipped checks for added terms and cartridge verdicts"
	}
	fmt.Printf("XYZ HARD GATE PASS: 0 external deps | 0 doctor findings | 0 matched privacy tokens | required files present | scanned claims registered in docs/claims.tsv | %s\n", scope)
}
