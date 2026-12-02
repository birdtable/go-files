package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// TestTheLinterIsBuiltByGoBuildOAndNeverByGoTool reads the gate's own code and holds buildLinter
// to one command that builds golangci-lint, go build -o, with tools/golangci-lint.mod and the
// golangciLint package, and holds every file of the gate to no command that names go tool or go
// run beside golangci-lint. Taskfile.yml's TestTheLintStepsBuildTheirOwnGolangciLintAndRunNoGoTool
// holds the tasks to the step; this holds the step to the build.
//
// What it costs when this fails: lint, run in two clones at once or beside lint-here on a cold
// cache, runs "DO NOT USE - invalid binary cache entry" as the linter some of the time, and its row
// is red with no line of the tree linted.
func TestTheLinterIsBuiltByGoBuildOAndNeverByGoTool(t *testing.T) {
	t.Parallel()
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	builds := 0
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, name, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, decl := range f.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok {
				continue
			}
			ast.Inspect(fn, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpr)
				if !ok {
					return true
				}
				words, linter := callWords(call)
				if !linter {
					return true
				}
				at := fset.Position(call.Pos())
				if slices.Contains(words, "tool") || slices.Contains(words, "run") {
					t.Errorf("%s: %s runs golangci-lint by %q, through go tool or go run, whose program a second go command linking it at once may name while its cache entry is empty", at, fn.Name.Name, words)
				}
				if fn.Name.Name == "buildLinter" && slices.Equal(words, []string{"go", "build", "-modfile=tools/golangci-lint.mod", "-o"}) {
					builds++
				}
				return true
			})
		}
	}
	if builds != 1 {
		t.Errorf("buildLinter has %d calls that run go build -modfile=tools/golangci-lint.mod -o for golangciLint, and want one", builds)
	}
}

// callWords is the string literals among call's arguments, in order, and whether an argument names
// golangci-lint: the golangciLint const, or a literal that holds golangci-lint.
func callWords(call *ast.CallExpr) ([]string, bool) {
	var words []string
	linter := false
	for _, arg := range call.Args {
		switch a := arg.(type) {
		case *ast.BasicLit:
			if a.Kind != token.STRING {
				continue
			}
			s, err := strconv.Unquote(a.Value)
			if err != nil {
				continue
			}
			if strings.Contains(s, "golangci-lint") && !strings.HasPrefix(s, "-modfile=") {
				linter = true
				continue
			}
			words = append(words, s)
		case *ast.Ident:
			if a.Name == "golangciLint" {
				linter = true
			}
		}
	}
	return words, linter
}
