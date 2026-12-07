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

// builtTool is a tool a step of the gate builds: the function that builds it, the const that names
// its package, a word every literal that names it holds, and its modfile.
type builtTool struct{ fn, pkg, word, modfile string }

// builtTools is golangci-lint, built by the lint, plants and gragas steps, apigate, built by the
// api step, and gragas, built by the gragas step.
func builtTools() []builtTool {
	return []builtTool{
		{"buildLinter", "golangciLint", "golangci-lint", "-modfile=tools/golangci-lint.mod"},
		{"buildAPIGate", "apigatePkg", "apigate", "-modfile=tools/apigate.mod"},
		{"buildGragas", "gragasPkg", "gragas", "-modfile=tools/gragas.mod"},
	}
}

// TestTheToolsAreBuiltByGoBuildOAndNeverByGoTool reads the gate's own code and holds buildLinter,
// buildAPIGate and buildGragas each to one command that builds its tool, go build -o, with the
// tool's modfile and package, and holds every file of the gate to no command that names go tool or
// go run beside golangci-lint, apigate or gragas. Taskfile.yml's TestTheLintStepsBuildTheirOwnGolangciLintAndRunNoGoTool
// and TestTheAPITaskRunsTheGatesAPIStepAndNoGoTool hold the tasks to the steps; this holds the steps
// to the build.
//
// What it costs when this fails: lint or api, run in two clones at once or beside lint-here on a
// cold cache, runs "DO NOT USE - invalid binary cache entry" as the tool some of the time, and its
// row is red with no line of the tree read.
func TestTheToolsAreBuiltByGoBuildOAndNeverByGoTool(t *testing.T) {
	t.Parallel()
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	builds := map[string]int{}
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
				for _, tool := range builtTools() {
					words, named := callWords(call, tool)
					if !named {
						continue
					}
					at := fset.Position(call.Pos())
					if slices.Contains(words, "tool") || slices.Contains(words, "run") {
						t.Errorf("%s: %s runs %s by %q, through go tool or go run, whose program a second go command linking it at once may name while its cache entry is empty", at, fn.Name.Name, tool.word, words)
					}
					if fn.Name.Name == tool.fn && slices.Equal(words, []string{"go", "build", tool.modfile, "-o"}) {
						builds[tool.fn]++
					}
				}
				return true
			})
		}
	}
	for _, tool := range builtTools() {
		if builds[tool.fn] != 1 {
			t.Errorf("%s has %d calls that run go build %s -o for %s, and want one", tool.fn, builds[tool.fn], tool.modfile, tool.pkg)
		}
	}
}

// callWords is the string literals among call's arguments, in order, and whether an argument names
// tool: its package's const, or a literal that holds its word.
func callWords(call *ast.CallExpr, tool builtTool) ([]string, bool) {
	var words []string
	named := false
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
			if strings.Contains(s, tool.word) && !strings.HasPrefix(s, "-modfile=") {
				named = true
				continue
			}
			words = append(words, s)
		case *ast.Ident:
			if a.Name == tool.pkg {
				named = true
			}
		}
	}
	return words, named
}
