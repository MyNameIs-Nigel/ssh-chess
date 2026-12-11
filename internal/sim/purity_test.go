package sim

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"strconv"
	"strings"
	"testing"
)

// The purity contract, enforced rather than trusted.
//
// docs/README.md convention 3 says internal/sim never reads the wall clock and
// never uses an unseeded random source, and phase2/01's acceptance criteria
// spell it as a grep. A grep is not run by CI, so this is the grep as a test:
// it parses the package's own non-test source and fails on any reference to
// time.Now or to a math/rand-style generator.
//
// The stakes are the storage guarantee: a match is stored as its move list and
// rebuilt by replaying it, so an engine whose output depends on the time or on
// an unseeded seed decodes saved games into different games.

func parsePackageSource(t *testing.T) (*token.FileSet, []*ast.File) {
	t.Helper()
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatalf("read package directory: %v", err)
	}
	fset := token.NewFileSet()
	var files []*ast.File
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, name, nil, parser.ParseComments)
		if err != nil {
			t.Fatalf("parse package: %v", err)
		}
		if f.Name.Name == "sim" {
			files = append(files, f)
		}
	}
	if len(files) == 0 {
		t.Fatal("no source files found for package sim in .")
	}
	return fset, files
}

func TestNoWallClock(t *testing.T) {
	fset, files := parsePackageSource(t)
	for _, file := range files {
		ast.Inspect(file, func(n ast.Node) bool {
			sel, ok := n.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			ident, ok := sel.X.(*ast.Ident)
			if !ok {
				return true
			}
			if ident.Name == "time" && (sel.Sel.Name == "Now" || sel.Sel.Name == "Since" || sel.Sel.Name == "Until") {
				t.Errorf("%s: internal/sim must not read the wall clock (time.%s); take a nowMs argument instead",
					fset.Position(sel.Pos()), sel.Sel.Name)
			}
			return true
		})
	}
}

func TestNoUnseededRandomness(t *testing.T) {
	fset, files := parsePackageSource(t)
	banned := map[string]bool{
		"math/rand":    true,
		"math/rand/v2": true,
		"crypto/rand":  true,
	}
	for _, file := range files {
		for _, imp := range file.Imports {
			path, err := strconv.Unquote(imp.Path.Value)
			if err != nil {
				t.Fatalf("%s: bad import path %s", fset.Position(imp.Pos()), imp.Path.Value)
			}
			if banned[path] {
				t.Errorf("%s: internal/sim must not import %s; use the seeded splitmix64 in zobrist.go",
					fset.Position(imp.Pos()), path)
			}
		}
	}
}

// TestImportsStayMinimal keeps the engine free-standing. It may depend on a
// handful of standard-library packages and on nothing else at all — no theme,
// no view, no store, no match. That is what lets every other package depend on
// it without a cycle, and what keeps a "quick fix" from reaching into the TUI
// from inside the rules.
func TestImportsStayMinimal(t *testing.T) {
	allowed := map[string]bool{
		"errors":  true,
		"fmt":     true,
		"sort":    true,
		"strconv": true,
		"strings": true,
		"time":    true,
	}
	fset, files := parsePackageSource(t)
	for _, file := range files {
		for _, imp := range file.Imports {
			path, _ := strconv.Unquote(imp.Path.Value)
			if !allowed[path] {
				t.Errorf("%s: internal/sim imports %q; the engine must stay standalone",
					fset.Position(imp.Pos()), path)
			}
		}
	}
}

// TestNoGoroutinesOrLocks asserts the package has no concurrency at all. It is
// a pure library of value transformations; the match actor is the only thing
// in the system with a goroutine, and `go test -race` over this package should
// have nothing to find.
func TestNoGoroutinesOrLocks(t *testing.T) {
	fset, files := parsePackageSource(t)
	for _, file := range files {
		ast.Inspect(file, func(n ast.Node) bool {
			switch node := n.(type) {
			case *ast.GoStmt:
				t.Errorf("%s: internal/sim must not start goroutines", fset.Position(node.Pos()))
			case *ast.SelectorExpr:
				if ident, ok := node.X.(*ast.Ident); ok && ident.Name == "sync" {
					t.Errorf("%s: internal/sim must not need synchronisation", fset.Position(node.Pos()))
				}
			}
			return true
		})
	}
}
