package gofiles_test

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// imageTest is a line of .github/ci/image-tests.txt: a package's folder, and a test in it, or a
// subtest by its whole name.
type imageTest struct{ dir, name string }

// imageTests is .github/ci/image-tests.txt, its comments left out.
func imageTests(t *testing.T) []imageTest {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(".github", "ci", "image-tests.txt"))
	if err != nil {
		t.Fatal(err)
	}
	var list []imageTest
	for line := range strings.Lines(string(raw)) {
		if line = strings.TrimSpace(line); line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		f := strings.Fields(line)
		if len(f) != 2 {
			t.Fatalf(".github/ci/image-tests.txt: %q is not a folder and a test", line)
		}
		list = append(list, imageTest{f[0], f[1]})
	}
	return list
}

// TestTheImageTestsListIsEveryTestThatTakesTheTurn holds .github/ci/image-tests.txt to the tests
// that call imagetest.Turn, themselves or by a function of their package, which each test that makes
// a disk image calls first: each of them is in the list, by its name or a subtest's, and the list
// names no other. And go test's -skip, which the daily's Intel Mac leg is given the list by, knows
// no package, so no other package has a test of a name in it. The files are read, not built, so it
// holds on every system.
//
// What it costs when this fails: a test that mounts an image runs on the one leg that cannot be
// trusted to take it off, or one that mounts none is left out of it, and nobody is told.
func TestTheImageTestsListIsEveryTestThatTakesTheTurn(t *testing.T) {
	t.Parallel()
	calls := map[string]map[string][]string{} // by folder and function, the functions it calls
	err := filepath.WalkDir(".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && p != "." && (strings.HasPrefix(d.Name(), ".") || d.Name() == "testdata") {
			return filepath.SkipDir
		}
		if d.IsDir() || !strings.HasSuffix(p, "_test.go") {
			return nil
		}
		file, err := parser.ParseFile(token.NewFileSet(), p, nil, parser.SkipObjectResolution)
		if err != nil {
			return fmt.Errorf("a test file that does not parse: %w", err)
		}
		dir := path.Dir(filepath.ToSlash(p))
		if calls[dir] == nil {
			calls[dir] = map[string][]string{}
		}
		for _, decl := range file.Decls {
			if f, ok := decl.(*ast.FuncDecl); ok && f.Recv == nil && f.Body != nil {
				calls[dir][f.Name.Name] = append(calls[dir][f.Name.Name], callsIn(f.Body, dir)...)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	var want []imageTest
	declared := map[string][]string{} // by test, the folders that have one of its name
	for dir, funcs := range calls {
		for name := range funcs {
			if !strings.HasPrefix(name, "Test") {
				continue
			}
			declared[name] = append(declared[name], dir)
			if takesTheTurn(funcs, name, map[string]bool{}) {
				want = append(want, imageTest{dir, name})
			}
		}
	}
	var got []imageTest
	for _, it := range imageTests(t) {
		it.name, _, _ = strings.Cut(it.name, "/")
		got = append(got, it)
		if in := declared[it.name]; len(in) != 1 {
			t.Errorf("%s is a test of %q, and want it one of %s alone", it.name, in, it.dir)
		}
	}
	for _, it := range want {
		if !slices.Contains(got, it) {
			t.Errorf("%s %s takes the turn at the disk images, and .github/ci/image-tests.txt does not name it", it.dir, it.name)
		}
	}
	for _, it := range got {
		if !slices.Contains(want, it) {
			t.Errorf(".github/ci/image-tests.txt names %s %s, which takes no turn at the disk images", it.dir, it.name)
		}
	}
}

// turn is the name callsIn gives imagetest.Turn, which no function has.
const turn = "imagetest.Turn"

// callsIn is each function body calls by a bare name, in the package in dir, and turn where it
// calls imagetest.Turn.
func callsIn(body ast.Node, dir string) []string {
	var names []string
	ast.Inspect(body, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		switch f := call.Fun.(type) {
		case *ast.Ident:
			if f.Name == "Turn" && dir == "internal/imagetest" {
				names = append(names, turn)
			} else {
				names = append(names, f.Name)
			}
		case *ast.SelectorExpr:
			if x, ok := f.X.(*ast.Ident); ok && x.Name == "imagetest" && f.Sel.Name == "Turn" {
				names = append(names, turn)
			}
		}
		return true
	})
	return names
}

// takesTheTurn reports whether the function name of a package, whose functions' calls are funcs,
// calls imagetest.Turn, itself or by another of them. seen holds the ones already asked.
func takesTheTurn(funcs map[string][]string, name string, seen map[string]bool) bool {
	if name == turn {
		return true
	}
	if seen[name] {
		return false
	}
	seen[name] = true
	return slices.ContainsFunc(funcs[name], func(f string) bool { return takesTheTurn(funcs, f, seen) })
}
