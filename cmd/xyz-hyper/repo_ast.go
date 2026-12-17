package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
)

// RepoFileAST is one parsed non-test Go source file summary shared by genome_gen, atlas_gen, and map tools.
type RepoFileAST struct {
	Name  string
	Types []string
	Funcs []string
}

// ScanRepoAST walks one Go directory once and extracts exported types and functions via Go stdlib AST.
func ScanRepoAST(srcDir string) ([]RepoFileAST, error) {
	fset := token.NewFileSet()
	entries, err := os.ReadDir(srcDir)
	if err != nil {
		return nil, err
	}
	var out []RepoFileAST
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".go") || strings.HasSuffix(e.Name(), "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, filepath.Join(srcDir, e.Name()), nil, 0)
		if err != nil {
			continue
		}
		out = append(out, extractFileAST(e.Name(), f))
	}
	return out, nil
}

func extractFileAST(name string, f *ast.File) RepoFileAST {
	info := RepoFileAST{Name: name}
	for _, decl := range f.Decls {
		switch d := decl.(type) {
		case *ast.GenDecl:
			if d.Tok == token.TYPE {
				for _, spec := range d.Specs {
					if ts, ok := spec.(*ast.TypeSpec); ok && ts.Name.IsExported() {
						info.Types = append(info.Types, ts.Name.Name)
					}
				}
			}
		case *ast.FuncDecl:
			if d.Name.IsExported() {
				label := d.Name.Name
				if d.Recv != nil && len(d.Recv.List) > 0 {
					label = "." + label
				}
				info.Funcs = append(info.Funcs, label)
			}
		}
	}
	return info
}
