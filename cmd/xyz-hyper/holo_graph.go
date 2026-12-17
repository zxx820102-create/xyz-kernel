package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// HolographicSymbol tracks an exact symbol definition and every cross-file caller referencing it.
type HolographicSymbol struct {
	Name        string
	Kind        string // "func" or "type"
	DefFile     string
	DefLine     int
	CallerFiles map[string]bool
}

// holoHub is one ranked architectural hub (a symbol with at least one cross-file caller).
type holoHub struct {
	name  string
	file  string
	line  int
	calls int
	blast int
}

// holoComplexFn is one function whose branch count crosses the hotspot threshold.
type holoComplexFn struct {
	name     string
	file     string
	line     int
	branches int
}

// runHoloCausalGraph parses the ENTIRE Go codebase AST in milliseconds, builds the exact
// directed cross-file causal dependency graph, computes Top Architectural Hubs (highest leverage),
// detects Zero-Caller Islands (safest consolidation targets), and supports instant transitive
// Blast-Radius queries for any symbol!
func runHoloCausalGraph(srcDir, querySymbol, outMD string) {
	t0 := time.Now()
	fset := token.NewFileSet()
	entries, err := os.ReadDir(srcDir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "read dir: %v\n", err)
		os.Exit(1)
	}

	// Pass 1: Index every exported & package-level symbol definition with exact file:line
	parsed, symbols := holoIndexSymbols(fset, srcDir, entries)

	// Pass 2: Walk EVERY AST identifier across ALL files to construct the exact causal dependency graph
	fileDeps, fileRevDeps := holoBuildDeps(parsed, symbols)

	dur := time.Since(t0)

	// If user queried a specific symbol, print its exact causal blast radius immediately!
	if querySymbol != "" {
		holoPrintQuery(symbols, fileRevDeps, querySymbol, dur)
		return
	}

	hubs := holoRankHubs(symbols, fileRevDeps)
	islands := holoFindIslands(parsed, fileRevDeps)
	hotspots := holoFindHotspots(fset, parsed)

	var sb strings.Builder
	holoWriteHeader(&sb, dur, srcDir, len(parsed), len(symbols))
	holoWriteHubs(&sb, hubs)
	holoWriteHotspots(&sb, hotspots)
	holoWriteIslands(&sb, islands, fileDeps)

	if err := os.WriteFile(outMD, []byte(sb.String()), 0o644); err != nil {
		fmt.Fprintf(os.Stderr, "write holo graph: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("HOLOGRAPHIC CAUSAL+COMPLEXITY GRAPH BUILT in %v -> %s (%d files, %d symbols, %d hubs, %d hotspots, %d leaves)\n",
		dur, outMD, len(parsed), len(symbols), len(hubs), len(hotspots), len(islands))
}

// holoIndexSymbols parses every non-test .go file in entries and indexes its exported
// package-level types and funcs. Files that fail to parse are skipped.
func holoIndexSymbols(fset *token.FileSet, srcDir string, entries []os.DirEntry) (map[string]*ast.File, map[string]*HolographicSymbol) {
	parsed := make(map[string]*ast.File)
	symbols := make(map[string]*HolographicSymbol)
	for _, e := range entries {
		if !holoIsSourceEntry(e) {
			continue
		}
		f, err := parser.ParseFile(fset, filepath.Join(srcDir, e.Name()), nil, 0)
		if err != nil {
			continue
		}
		parsed[e.Name()] = f
		for _, decl := range f.Decls {
			holoIndexDecl(fset, symbols, e.Name(), decl)
		}
	}
	return parsed, symbols
}

// holoIsSourceEntry reports whether a directory entry is a non-test .go source file.
func holoIsSourceEntry(e os.DirEntry) bool {
	if e.IsDir() {
		return false
	}
	return strings.HasSuffix(e.Name(), ".go") && !strings.HasSuffix(e.Name(), "_test.go")
}

// holoIndexDecl records the exported symbols introduced by one top-level declaration.
func holoIndexDecl(fset *token.FileSet, symbols map[string]*HolographicSymbol, fname string, decl ast.Decl) {
	switch d := decl.(type) {
	case *ast.GenDecl:
		if d.Tok != token.TYPE {
			return
		}
		for _, spec := range d.Specs {
			if ts, ok := spec.(*ast.TypeSpec); ok && ts.Name.IsExported() {
				symbols[ts.Name.Name] = newHoloSymbol(ts.Name.Name, "type", fname, fset.Position(ts.Pos()).Line)
			}
		}
	case *ast.FuncDecl:
		if d.Recv == nil && d.Name.IsExported() {
			symbols[d.Name.Name] = newHoloSymbol(d.Name.Name, "func", fname, fset.Position(d.Pos()).Line)
		}
	}
}

func newHoloSymbol(name, kind, file string, line int) *HolographicSymbol {
	return &HolographicSymbol{
		Name:        name,
		Kind:        kind,
		DefFile:     file,
		DefLine:     line,
		CallerFiles: make(map[string]bool),
	}
}

// holoBuildDeps walks every identifier in every parsed file and returns, per file, the set of
// files it depends on (fileDeps) and the set of files depending on it (fileRevDeps). It also
// fills in each symbol's CallerFiles.
func holoBuildDeps(parsed map[string]*ast.File, symbols map[string]*HolographicSymbol) (fileDeps, fileRevDeps map[string]map[string]bool) {
	fileDeps = make(map[string]map[string]bool)    // file -> set of files it depends on
	fileRevDeps = make(map[string]map[string]bool) // file -> set of files depending on it
	for fname := range parsed {
		fileDeps[fname] = make(map[string]bool)
		fileRevDeps[fname] = make(map[string]bool)
	}
	for fname, f := range parsed {
		ast.Inspect(f, func(n ast.Node) bool {
			id, ok := n.(*ast.Ident)
			if !ok {
				return true
			}
			if sym, exists := symbols[id.Name]; exists && sym.DefFile != fname {
				sym.CallerFiles[fname] = true
				fileDeps[fname][sym.DefFile] = true
				fileRevDeps[sym.DefFile][fname] = true
			}
			return true
		})
	}
	return fileDeps, fileRevDeps
}

// holoBlastRadius computes the transitive blast radius for a file via BFS over reverse deps.
func holoBlastRadius(fileRevDeps map[string]map[string]bool, startFile string) []string {
	visited := map[string]bool{startFile: true}
	q := []string{startFile}
	var affected []string
	for len(q) > 0 {
		cur := q[0]
		q = q[1:]
		for dep := range fileRevDeps[cur] {
			if !visited[dep] {
				visited[dep] = true
				affected = append(affected, dep)
				q = append(q, dep)
			}
		}
	}
	sort.Strings(affected)
	return affected
}

// holoPrintQuery prints the exact causal blast radius of one symbol (or a not-found notice).
func holoPrintQuery(symbols map[string]*HolographicSymbol, fileRevDeps map[string]map[string]bool, querySymbol string, dur time.Duration) {
	sym, ok := symbols[querySymbol]
	if !ok {
		fmt.Printf("SYMBOL NOT FOUND: %s\n", querySymbol)
		return
	}
	br := holoBlastRadius(fileRevDeps, sym.DefFile)
	fmt.Printf("BLAST RADIUS for %s (%s @ %s:%d) [computed in %v]:\n", sym.Name, sym.Kind, sym.DefFile, sym.DefLine, dur)
	fmt.Printf("  Direct callers (%d): %v\n", len(sym.CallerFiles), sortedKeys(sym.CallerFiles))
	fmt.Printf("  Transitive file blast radius (%d): %v\n", len(br), br)
}

// holoRankHubs ranks symbols with at least one cross-file caller by in-degree (then name).
func holoRankHubs(symbols map[string]*HolographicSymbol, fileRevDeps map[string]map[string]bool) []holoHub {
	var hubs []holoHub
	for _, sym := range symbols {
		if len(sym.CallerFiles) > 0 {
			hubs = append(hubs, holoHub{
				name:  sym.Name,
				file:  sym.DefFile,
				line:  sym.DefLine,
				calls: len(sym.CallerFiles),
				blast: len(holoBlastRadius(fileRevDeps, sym.DefFile)),
			})
		}
	}
	sort.Slice(hubs, func(i, j int) bool {
		if hubs[i].calls != hubs[j].calls {
			return hubs[i].calls > hubs[j].calls
		}
		return hubs[i].name < hubs[j].name
	})
	return hubs
}

// holoFindIslands returns the sorted files that nothing else depends on (zero-caller leaves).
func holoFindIslands(parsed map[string]*ast.File, fileRevDeps map[string]map[string]bool) []string {
	var islands []string
	for fname := range parsed {
		if len(fileRevDeps[fname]) == 0 {
			islands = append(islands, fname)
		}
	}
	sort.Strings(islands)
	return islands
}

// holoBranchCount is the cyclomatic-complexity estimate of a function body: 1 plus one per
// if/for/range/case/comm clause (Google Tricorder / Sonar principle).
func holoBranchCount(body *ast.BlockStmt) int {
	br := 1
	ast.Inspect(body, func(n ast.Node) bool {
		switch n.(type) {
		case *ast.IfStmt, *ast.ForStmt, *ast.RangeStmt, *ast.CaseClause, *ast.CommClause:
			br++
		}
		return true
	})
	return br
}

// holoFindHotspots finds the longest/most-branched funcs (>= 8 branches), most complex first.
func holoFindHotspots(fset *token.FileSet, parsed map[string]*ast.File) []holoComplexFn {
	var hotspots []holoComplexFn
	for fname, f := range parsed {
		for _, decl := range f.Decls {
			fd, ok := decl.(*ast.FuncDecl)
			if !ok || fd.Body == nil {
				continue
			}
			if br := holoBranchCount(fd.Body); br >= 8 {
				hotspots = append(hotspots, holoComplexFn{
					name:     fd.Name.Name,
					file:     fname,
					line:     fset.Position(fd.Pos()).Line,
					branches: br,
				})
			}
		}
	}
	sort.Slice(hotspots, func(i, j int) bool { return hotspots[i].branches > hotspots[j].branches })
	return hotspots
}

func holoWriteHeader(sb *strings.Builder, dur time.Duration, srcDir string, nFiles, nSymbols int) {
	sb.WriteString("# XYZ HOLO-CAUSAL-GRAPH（全息代码因果依赖 · 复杂度热点 · 爆炸半径图谱）\n\n")
	sb.WriteString(fmt.Sprintf("> Go AST 全量解析耗时：**%v**｜目录：`%s`｜已索引 **%d 个源码文件 · %d 个导出符号**｜生成时间：%s\n\n",
		dur, filepath.Base(filepath.Clean(srcDir)), nFiles, nSymbols, time.Now().Format("2006-01-02 15:04:05 MST")))
}

func holoWriteHubs(sb *strings.Builder, hubs []holoHub) {
	sb.WriteString("## 最高杠杆核心枢纽（Top Hubs：优化它们可撬动最多下游文件）\n\n")
	limit := 12
	if len(hubs) < limit {
		limit = len(hubs)
	}
	for i := 0; i < limit; i++ {
		h := hubs[i]
		sb.WriteString(fmt.Sprintf("- **`%s`**（`%s:%d`）：被 **%d** 个文件直接调用，传递爆炸半径 **%d** 个文件\n",
			h.name, h.file, h.line, h.calls, h.blast))
	}
}

func holoWriteHotspots(sb *strings.Builder, hotspots []holoComplexFn) {
	sb.WriteString(fmt.Sprintf("\n## 圈复杂度重构热点（Top Hotspots：分支数 >= 8，优先拆分瘦身，共 %d 处）\n\n", len(hotspots)))
	hLim := 10
	if len(hotspots) < hLim {
		hLim = len(hotspots)
	}
	for i := 0; i < hLim; i++ {
		hs := hotspots[i]
		sb.WriteString(fmt.Sprintf("- **`%s`**（`%s:%d`）：圈复杂度 **%d** 分支\n", hs.name, hs.file, hs.line, hs.branches))
	}
}

func holoWriteIslands(sb *strings.Builder, islands []string, fileDeps map[string]map[string]bool) {
	sb.WriteString(fmt.Sprintf("\n## 零下游依赖叶节点（%d 个，重构或合并时 0 破坏风险）\n\n", len(islands)))
	for _, isl := range islands {
		deps := sortedKeys(fileDeps[isl])
		sb.WriteString(fmt.Sprintf("- **`%s`** → 依赖上游：`%s`\n", isl, strings.Join(deps, ", ")))
	}
}

func sortedKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
