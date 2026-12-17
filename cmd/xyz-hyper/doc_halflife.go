package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var mdLinkRe = regexp.MustCompile(`\[[^\]]+\]\(([^)\s]+)\)`)

// CheckDocBrokenLinks absorbs body/halflife's broken-link audit into the zero-dep Go hard gate:
// every local relative markdown link in boot/entry docs must resolve to a real file or directory.
func CheckDocBrokenLinks(repoRoot string) []string {
	bootDocs := []string{
		"README.md",
		"README.zh-CN.md",
		"CONTRIBUTING.md",
		"AGENTS.md",
		"CLAUDE.md",
		"GEMINI.md",
		"llms.txt",
		"docs/START-HERE.md",
		"docs/EVIDENCE-CIRCUIT.md",
		"scripts/memory/README.md",
	}
	var broken []string
	for _, rel := range bootDocs {
		full := filepath.Join(repoRoot, rel)
		raw, err := os.ReadFile(full)
		if err != nil {
			continue
		}
		docDir := filepath.Dir(full)
		for _, m := range mdLinkRe.FindAllStringSubmatch(string(raw), -1) {
			target := m[1]
			if strings.HasPrefix(target, "http://") || strings.HasPrefix(target, "https://") ||
				strings.HasPrefix(target, "mailto:") || strings.HasPrefix(target, "#") {
				continue
			}
			clean := strings.SplitN(target, "#", 2)[0]
			if clean == "" {
				continue
			}
			resolved := filepath.Join(docDir, filepath.FromSlash(clean))
			if _, statErr := os.Stat(resolved); statErr != nil {
				broken = append(broken, fmt.Sprintf("%s -> broken link %q", rel, target))
			}
		}
	}
	return broken
}
