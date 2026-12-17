package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// ChangeClass implements the 4-level constitutional change classifier absorbed from
// core/contracts/change-classes.json: constitution > law > policy > implementation.
// Touching constitution or law returns exit code 3 (NEEDS_OWNER) even when all tests pass.
type ChangeClass string

const (
	ClassConstitution   ChangeClass = "constitution"
	ClassLaw            ChangeClass = "law"
	ClassPolicy         ChangeClass = "policy"
	ClassImplementation ChangeClass = "implementation"
)

func classRank(c ChangeClass) int {
	switch c {
	case ClassConstitution:
		return 4
	case ClassLaw:
		return 3
	case ClassPolicy:
		return 2
	default:
		return 1
	}
}

// ClassifyPath determines the governance sensitivity of one repository-relative path.
func ClassifyPath(rel string) ChangeClass {
	p := filepath.ToSlash(strings.TrimPrefix(rel, "./"))
	switch {
	case p == "SECURITY.md" || p == "GOVERNANCE.md" || p == "LICENSE" || p == "go.mod" ||
		p == "docs/XYZ-FORMAT-SPEC-v2.md" || strings.HasPrefix(p, "kernel/healing/") ||
		p == "kernel/bitemporal_sovereignty.go":
		return ClassConstitution
	case p == "coverage.baseline" || p == "deadcode.baseline" || p == "docs/claims.tsv" ||
		p == "kernel/portable_capsule.go" || p == "kernel/consent_capability.go" ||
		strings.HasPrefix(p, "verifiers/") || strings.HasPrefix(p, ".github/workflows/"):
		return ClassLaw
	case p == "AGENTS.md" || p == "CLAUDE.md" || p == "GEMINI.md" || p == "Makefile" ||
		p == "TASKS.json" || strings.HasPrefix(p, "docs/"):
		return ClassPolicy
	default:
		return ClassImplementation
	}
}

// ClassifyChangedPaths returns the highest governance class touched across paths.
func ClassifyChangedPaths(paths []string) (ChangeClass, []string) {
	highest := ClassImplementation
	var escalated []string
	for _, p := range paths {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		c := ClassifyPath(p)
		if classRank(c) > classRank(highest) {
			highest = c
		}
		if classRank(c) >= classRank(ClassLaw) {
			escalated = append(escalated, fmt.Sprintf("%s (%s)", p, c))
		}
	}
	return highest, escalated
}

func cmdChangeClass(args []string) {
	paths := args[2:]
	if len(paths) == 0 {
		out, err := exec.Command("git", "diff", "--name-only", "HEAD").Output()
		if err == nil {
			for _, line := range strings.Split(string(out), "\n") {
				if strings.TrimSpace(line) != "" {
					paths = append(paths, strings.TrimSpace(line))
				}
			}
		}
	}
	cls, escalated := ClassifyChangedPaths(paths)
	fmt.Printf("XYZ CHANGE-CLASS: %s (%d path(s), %d owner-review)\n", cls, len(paths), len(escalated))
	for _, e := range escalated {
		fmt.Printf("  [NEEDS_OWNER] %s\n", e)
	}
	if classRank(cls) >= classRank(ClassLaw) {
		os.Exit(3)
	}
}
