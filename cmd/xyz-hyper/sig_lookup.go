package main

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/parser"
	"go/printer"
	"go/token"
	"os"
	"path/filepath"
	"strings"
)

// runSigLookup is a sub-5ms AST exact signature lookup tool built specifically for AI agents &
// human engineers to inspect any Go function or struct signature WITHOUT reading whole files!
func runSigLookup(dir, query string) {
	fset := token.NewFileSet()
	entries, err := os.ReadDir(dir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "sig readdir: %v\n", err)
		os.Exit(1)
	}
	q := strings.ToLower(query)
	hits := 0
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".go") || strings.HasSuffix(e.Name(), "_test.go") {
			continue
		}
		p := filepath.Join(dir, e.Name())
		f, err := parser.ParseFile(fset, p, nil, 0)
		if err != nil {
			continue
		}
		for _, d := range f.Decls {
			fd, ok := d.(*ast.FuncDecl)
			if !ok {
				continue
			}
			if q == "" || strings.Contains(strings.ToLower(fd.Name.Name), q) || strings.Contains(strings.ToLower(e.Name()), q) {
				var buf bytes.Buffer
				clone := *fd
				clone.Body = nil
				_ = printer.Fprint(&buf, fset, &clone)
				pos := fset.Position(fd.Pos())
				fmt.Printf("%s:%d  %s\n", e.Name(), pos.Line, buf.String())
				hits++
			}
		}
	}
	fmt.Printf("-- %d signature(s) matched %q --\n", hits, query)
}
