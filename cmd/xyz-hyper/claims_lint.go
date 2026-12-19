package main

// Claims lint (TT-12): every number or promotional phrase that a reader could take as a
// fact must point back to a source. The registry is docs/claims.tsv:
//
//	claim <TAB> file:line <TAB> source (a Test name) <TAB> status [<TAB> note]
//
// The scan is deliberately dumb and fail-closed: it lists what it finds, and anything
// found must have a row. Line numbers in the registry are hints; identity is
// (file, claim text), counted, so unrelated edits never break the registry.
//
// Statuses:
//   - "有出处"                  the source column names a Test function that exists in the repo
//   - "常量·非主张"             a plain code constant (port, buffer size, seed), not a statement to a reader
//   - "无出处·待维护者定措辞"   exists today without a source; wording is the owner's call
//
// The count of "无出处·待维护者定措辞" rows may only fall: claimsUnsourcedCap. Raising it
// is changing the ruler and belongs to the owner. A new number or phrase therefore needs
// either a real test as its source, or an honest "常量·非主张" row a reviewer can see.
// Added lines matching docs/claim-terms.tsv always need the real test.

import (
	"bufio"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// claimsUnsourcedCap is the number of registry rows allowed to carry the unsourced status. Only lower it.
const claimsUnsourcedCap = 20

const (
	claimSourced   = "有出处"
	claimConstant  = "常量·非主张"
	claimUnsourced = "无出处·待维护者定措辞"
)

var (
	// 4+ digit runs or comma-grouped numbers; leading zero (octal modes) and rgb()/colour lines are skipped.
	claimNumberRe = regexp.MustCompile(`(?:^|[^0-9A-Za-z_.#])(\d{1,3}(?:,\d{3})+|\d{4,})(?:[^0-9A-Za-z_]|$)`)
	claimUnitRe   = regexp.MustCompile(`(?i)(?:^|[^0-9A-Za-z_.])(\d+(?:\.\d+)?\s?(?:ns|µs|μs|us))\b`)
	// word patterns are assembled so this file never matches itself
	claimShoutRe = regexp.MustCompile(`\bACTUAL` + `LY\b`)
	claimWordRes = []*regexp.Regexp{
		regexp.MustCompile(`(?i)\bnano` + `second\b`),
		regexp.MustCompile(`(?i)\b0 (?:functional )?or` + `phan`),
		regexp.MustCompile(`(?i)\bcontinu` + `ously\b`),
		claimShoutRe,
		regexp.MustCompile(`(?i)\bpar` + `ity\b`),
	}
	claimTestNameRe = regexp.MustCompile(`\bTest[A-Za-z0-9_]+\b`)
)

type claimHit struct {
	file  string
	line  int
	token string
}

func scanLineClaims(file string, lineNo int, line string, numbers bool) []claimHit {
	var hits []claimHit
	add := func(tok string) { hits = append(hits, claimHit{file, lineNo, tok}) }
	if numbers && !strings.Contains(strings.ToLower(line), "rgb") {
		for _, m := range claimNumberRe.FindAllStringSubmatch(line, -1) {
			tok := m[1]
			if strings.HasPrefix(tok, "0") || tok == "2006" {
				continue
			}
			add(tok)
		}
	}
	for _, m := range claimUnitRe.FindAllStringSubmatch(line, -1) {
		add(strings.ToLower(strings.ReplaceAll(m[1], " ", "")))
	}
	for _, re := range claimWordRes {
		for _, m := range re.FindAllString(line, -1) {
			if re == claimShoutRe {
				add(m)
			} else {
				add(strings.ToLower(m))
			}
		}
	}
	return hits
}

func scanClaims(repoRoot string) ([]claimHit, error) {
	var hits []claimHit
	scanFile := func(rel string, numbers bool) error {
		f, err := os.Open(filepath.Join(repoRoot, filepath.FromSlash(rel)))
		if err != nil {
			if os.IsNotExist(err) {
				return nil
			}
			return err
		}
		defer f.Close()
		sc := bufio.NewScanner(f)
		sc.Buffer(make([]byte, 0, 1<<16), 1<<23)
		for n := 1; sc.Scan(); n++ {
			hits = append(hits, scanLineClaims(rel, n, sc.Text(), numbers)...)
		}
		return sc.Err()
	}
	for _, rel := range []string{"README.md", "SECURITY.md"} {
		if err := scanFile(rel, false); err != nil {
			return nil, err
		}
	}
	cmdDir := filepath.Join(repoRoot, "cmd")
	if _, err := os.Stat(cmdDir); err == nil {
		err := filepath.WalkDir(cmdDir, func(p string, d fs.DirEntry, werr error) error {
			if werr != nil {
				return werr
			}
			if d.IsDir() || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
				return nil
			}
			rel, _ := filepath.Rel(repoRoot, p)
			return scanFile(filepath.ToSlash(rel), true)
		})
		if err != nil {
			return nil, err
		}
	}
	return hits, nil
}

type claimKey struct{ file, token string }

type claimRow struct {
	token, file, source, status string
	line                        int
}

func readClaimRows(repoRoot string) ([]claimRow, []string) {
	raw, err := os.ReadFile(filepath.Join(repoRoot, "docs", "claims.tsv"))
	if err != nil {
		return nil, nil // no registry: every hit will be reported as unregistered
	}
	return parseClaimRows(raw)
}

func parseClaimRows(raw []byte) ([]claimRow, []string) {
	var rows []claimRow
	var problems []string
	for i, ln := range strings.Split(string(raw), "\n") {
		ln = strings.TrimRight(ln, "\r")
		if strings.TrimSpace(ln) == "" || strings.HasPrefix(ln, "#") {
			continue
		}
		cols := strings.Split(ln, "\t")
		if i == 0 && cols[0] == "主张" {
			continue
		}
		if len(cols) < 4 {
			problems = append(problems, fmt.Sprintf("docs/claims.tsv:%d: need 4 tab-separated columns (claim, file:line, source, status)", i+1))
			continue
		}
		loc := cols[1]
		file, lineNo := loc, 0
		if k := strings.LastIndex(loc, ":"); k >= 0 {
			file = loc[:k]
			fmt.Sscanf(loc[k+1:], "%d", &lineNo)
		}
		rows = append(rows, claimRow{token: cols[0], file: file, source: cols[2], status: strings.TrimSpace(cols[3]), line: lineNo})
	}
	return rows, problems
}

// Resolve the standard testing import in this file, including local aliases.
func testingImportName(file *ast.File) string {
	for _, imp := range file.Imports {
		if path, err := strconv.Unquote(imp.Path.Value); err != nil || path != "testing" {
			continue
		}
		if imp.Name == nil {
			return "testing"
		}
		if imp.Name.Name != "_" {
			return imp.Name.Name
		}
	}
	return ""
}

func isClaimTest(fn *ast.FuncDecl, pkg string) bool {
	suffix, ok := strings.CutPrefix(fn.Name.Name, "Test")
	first, _ := utf8.DecodeRuneInString(suffix)
	if !ok || suffix == "" || unicode.IsLower(first) {
		return false
	}
	if fn.Recv != nil || fn.Body == nil || fn.Type.TypeParams != nil ||
		fn.Type.Params.NumFields() != 1 || fn.Type.Results.NumFields() != 0 {
		return false
	}
	ptr, ok := ast.Unparen(fn.Type.Params.List[0].Type).(*ast.StarExpr)
	if !ok {
		return false
	}
	switch typ := ast.Unparen(ptr.X).(type) {
	case *ast.SelectorExpr:
		id, ok := ast.Unparen(typ.X).(*ast.Ident)
		return ok && id.Name == pkg && typ.Sel.Name == "T"
	case *ast.Ident:
		return pkg == "." && typ.Name == "T"
	}
	return false
}

func repoTestNames(repoRoot string) map[string]bool {
	names := map[string]bool{}
	fset := token.NewFileSet()
	_ = filepath.WalkDir(repoRoot, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		name := d.Name()
		hidden := strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_")
		if d.IsDir() {
			if p != repoRoot && (hidden || name == "testdata" || name == "vendor" || name == "bin" || name == "node_modules") {
				return filepath.SkipDir
			}
			return nil
		}
		if hidden || !d.Type().IsRegular() || !strings.HasSuffix(name, "_test.go") {
			return nil
		}
		file, err := parser.ParseFile(fset, p, nil, parser.SkipObjectResolution)
		if err != nil {
			return nil
		}
		pkg := testingImportName(file)
		if pkg == "" {
			return nil
		}
		for _, decl := range file.Decls {
			if fn, ok := decl.(*ast.FuncDecl); ok && isClaimTest(fn, pkg) {
				names[fn.Name.Name] = true
			}
		}
		return nil
	})
	return names
}

// CheckClaims returns one problem line per violation; empty means the registry covers the tree.
func CheckClaims(repoRoot string) ([]string, error) {
	hits, err := scanClaims(repoRoot)
	if err != nil {
		return nil, err
	}
	rows, problems := readClaimRows(repoRoot)
	have := map[claimKey]int{}
	sourced := map[claimKey]int{}
	unsourced := 0
	var tests map[string]bool
	for _, r := range rows {
		k := claimKey{r.file, r.token}
		have[k]++
		switch r.status {
		case claimSourced:
			if tests == nil {
				tests = repoTestNames(repoRoot)
			}
			name := claimTestNameRe.FindString(r.source)
			if name == "" || !tests[name] {
				problems = append(problems, fmt.Sprintf("docs/claims.tsv: %s %q is marked sourced but %q is not an existing Test function", r.file, r.token, r.source))
			} else {
				sourced[k]++
			}
		case claimConstant:
		case claimUnsourced:
			unsourced++
		default:
			problems = append(problems, fmt.Sprintf("docs/claims.tsv: %s %q has unknown status %q", r.file, r.token, r.status))
		}
	}
	if unsourced > claimsUnsourcedCap {
		problems = append(problems, fmt.Sprintf("docs/claims.tsv: %d rows are unsourced, cap is %d (the count may only fall)", unsourced, claimsUnsourcedCap))
	}
	need := map[claimKey][]claimHit{}
	for _, h := range hits {
		k := claimKey{h.file, h.token}
		need[k] = append(need[k], h)
	}
	for k, hs := range need {
		for i := have[k]; i < len(hs); i++ {
			problems = append(problems, fmt.Sprintf("%s:%d: claim %q has no row in docs/claims.tsv (register it with a source, or remove it)", hs[i].file, hs[i].line, hs[i].token))
		}
	}
	if !isSourceArchive(repoRoot) {
		changes, err := changedGateLines(repoRoot)
		if err != nil {
			return nil, err
		}
		extra, err := checkAddedTerms(repoRoot, changes, sourced)
		if err != nil {
			return nil, err
		}
		problems = append(problems, extra...)
		problems = append(problems, checkCartridgeVerdicts(changes.added)...)
	}
	sort.Strings(problems)
	return problems, nil
}
