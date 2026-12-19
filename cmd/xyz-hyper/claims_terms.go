package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

const (
	claimTermsPath = "docs/claim-terms.tsv"
	claimsPath     = "docs/claims.tsv"
)

type claimTerm struct {
	match  *regexp.Regexp
	reason string
}

func readClaimTerms(root, base string) ([]claimTerm, error) {
	raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(claimTermsPath)))
	if err != nil {
		return nil, err
	}
	old, err := gateFileAt(root, base, claimTermsPath)
	if err != nil {
		return nil, err
	}
	if base != "" && old == nil {
		// Also protect the first version before the introducing branch lands.
		old, err = gateFileAt(root, "HEAD", claimTermsPath)
		if err != nil {
			return nil, err
		}
	}
	text := strings.ReplaceAll(string(raw), "\r\n", "\n")
	before := strings.ReplaceAll(string(old), "\r\n", "\n")
	if len(old) > 0 && !strings.HasPrefix(text+"\n", strings.TrimSuffix(before, "\n")+"\n") {
		return nil, fmt.Errorf("%s is append-only: preserve existing lines and add new terms at the end", claimTermsPath)
	}
	return parseClaimTerms(text)
}

func parseClaimTerms(text string) ([]claimTerm, error) {
	var terms []claimTerm
	seen := map[string]bool{}
	for i, line := range strings.Split(text, "\n") {
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		pattern, reason, _ := strings.Cut(line, "\t")
		re, err := regexp.Compile(pattern)
		if err != nil || re.MatchString("") || seen[pattern] || strings.TrimSpace(reason) == "" {
			return nil, fmt.Errorf("%s:%d: need a unique nonempty RE2 pattern, a tab and a reason", claimTermsPath, i+1)
		}
		terms = append(terms, claimTerm{re, reason})
		seen[pattern] = true
	}
	if len(terms) == 0 {
		return nil, fmt.Errorf("%s has no rules", claimTermsPath)
	}
	return terms, nil
}

// The dictionary and the source ledger quote the terms by design. Every
// other text file, including tests, comments and translated docs, is in scope.
func termHits(lines []gateLine, terms []claimTerm, visit func(claimKey, int, string)) {
	for _, line := range lines {
		if line.file == claimTermsPath || line.file == claimsPath {
			continue
		}
		for _, term := range terms {
			for _, token := range term.match.FindAllString(line.text, -1) {
				visit(claimKey{line.file, token}, line.line, term.reason)
			}
		}
	}
}

func checkAddedTerms(root string, changes gateChanges, sourced map[claimKey]int) ([]string, error) {
	terms, err := readClaimTerms(root, changes.base)
	if err != nil {
		return nil, err
	}

	// Reserve rows already used on the base branch. Removing an occurrence
	// releases its row, so editing surrounding text needs no new source.
	raw, err := gateFileAt(root, changes.base, claimsPath)
	if err != nil {
		return nil, err
	}
	reserved := map[claimKey]int{}
	rows, _ := parseClaimRows(raw)
	for _, row := range rows {
		if row.status == claimSourced {
			reserved[claimKey{row.file, row.token}]++
		}
	}
	termHits(changes.removed, terms, func(k claimKey, _ int, _ string) {
		if reserved[k] > 0 {
			reserved[k]--
		}
	})
	var problems []string
	termHits(changes.added, terms, func(k claimKey, line int, reason string) {
		if sourced[k] > reserved[k] {
			sourced[k]--
			return
		}
		problems = append(problems, fmt.Sprintf("%s:%d: claim %q needs 有出处 and an existing Test in %s. %s", k.file, line, k.token, claimsPath, reason))
	})
	return problems, nil
}
