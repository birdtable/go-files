package appdirs

import (
	"go/ast"
	"go/build"
	"go/parser"
	"go/token"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// Each system PerSystem has a field for is given that field as written, and any other system, a
// field left out and the zero PerSystem are "" and false. The rule is asked for each system by
// name, so every row runs on every system.
//
// What it costs when this fails: a program reads another system's path, or takes "" for a path and
// reads a file below its working folder.
func TestPerSystemGivesEachSystemItsOwnFieldAlone(t *testing.T) {
	t.Parallel()
	all := PerSystem{Darwin: "/d", Linux: "/l", Windows: `C:\w`}
	for _, c := range []struct {
		name, goos string
		p          PerSystem
		want       string
	}{
		{"every field", "darwin", all, "/d"},
		{"every field", "linux", all, "/l"},
		{"every field", "windows", all, `C:\w`},
		{"every field", "android", all, ""},
		{"every field", "ios", all, ""},
		{"every field", "freebsd", all, ""},
		{"every field", "", all, ""},
		{"no Darwin", "darwin", PerSystem{Linux: "/l", Windows: `C:\w`}, ""},
		{"no Linux", "linux", PerSystem{Darwin: "/d", Windows: `C:\w`}, ""},
		{"no Windows", "windows", PerSystem{Darwin: "/d", Linux: "/l"}, ""},
		{"no field", "darwin", PerSystem{}, ""},
		{"no field", "linux", PerSystem{}, ""},
		{"no field", "windows", PerSystem{}, ""},
		{"not clean", "linux", PerSystem{Linux: "a/../b//"}, "a/../b//"},
	} {
		if got, ok := c.p.on(c.goos); got != c.want || ok != (c.want != "") {
			t.Errorf("%s on %q: %q, %t, want %q, %t", c.name, c.goos, got, ok, c.want, c.want != "")
		}
	}
}

// Here is the rule's answer for the system the persystem_*.go files give. Which name each system
// builds is the next test's.
//
// What it costs when this fails: a program is handed another system's path on this one.
func TestPerSystemHereIsTheSystemItIsBuiltFor(t *testing.T) {
	t.Parallel()
	p := PerSystem{Darwin: "/d", Linux: "/l", Windows: `C:\w`}
	want, given := p.on(thisSystem)
	if got, ok := p.Here(); got != want || ok != given {
		t.Errorf("Here built for %q: %q, %t, want %q, %t", thisSystem, got, ok, want, given)
	}
}

// Every system Go builds for gives thisSystem in exactly one persystem_*.go file: its own name on
// macOS, Linux and Windows, and "" on every other, android and ios among them, which build linux's
// and darwin's files. The files are read by their constraints, so every system's is held on each.
//
// What it costs when this fails: appdirs does not compile on a system, or Here gives a path that
// was given for another.
func TestEachSystemBuildsItsOwnNameForPerSystem(t *testing.T) {
	t.Parallel()
	files, err := filepath.Glob("persystem_*.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, goos := range everyGOOS() {
		ctx := build.Default
		ctx.GOOS, ctx.GOARCH, ctx.BuildTags = goos, "arm64", nil
		var got []string
		for _, f := range files {
			if strings.HasSuffix(f, "_test.go") {
				continue
			}
			ok, err := ctx.MatchFile(".", f)
			if err != nil {
				t.Fatal(err)
			}
			if ok {
				got = append(got, systemIn(t, f))
			}
		}
		want := ""
		if goos == "darwin" || goos == "linux" || goos == "windows" {
			want = goos
		}
		if !slices.Equal(got, []string{want}) {
			t.Errorf("%s builds thisSystem as %q, want %q, once", goos, got, want)
		}
	}
}

// systemIn is the string the Go file f declares thisSystem as.
func systemIn(t *testing.T, f string) string {
	t.Helper()
	file, err := parser.ParseFile(token.NewFileSet(), f, nil, parser.SkipObjectResolution)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range file.Decls {
		g, ok := d.(*ast.GenDecl)
		if !ok || g.Tok != token.CONST || len(g.Specs) != 1 {
			continue
		}
		v, ok := g.Specs[0].(*ast.ValueSpec)
		if !ok || len(v.Names) != 1 || v.Names[0].Name != "thisSystem" || len(v.Values) != 1 {
			continue
		}
		if s, ok := v.Values[0].(*ast.BasicLit); ok && s.Kind == token.STRING {
			name, err := strconv.Unquote(s.Value)
			if err != nil {
				t.Fatal(err)
			}
			return name
		}
	}
	t.Fatalf("%s declares no thisSystem as one string", f)
	return ""
}
