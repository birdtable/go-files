package gofiles_test

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// overRead is each place src, a Go file, names GetSecurityInfo, GetNamedSecurityInfo,
// SecurityDescriptorFromString or BuildSecurityDescriptor of golang.org/x/sys/windows, the four
// callers of its copySelfRelativeSecurityDescriptor, whose copy of the descriptor the system
// answers reads at least 40 bytes, past the end of a shorter one, by whatever name the file
// imports that package, or an error where it imports it into its own scope, where no name marks a
// use.
func overRead(name string, src []byte) ([]string, error) {
	overReads := []string{"GetSecurityInfo", "GetNamedSecurityInfo", "SecurityDescriptorFromString", "BuildSecurityDescriptor"}
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, name, src, parser.SkipObjectResolution)
	if err != nil {
		return nil, err
	}
	names := map[string]bool{}
	for _, im := range f.Imports {
		p, err := strconv.Unquote(im.Path.Value)
		if err != nil {
			return nil, err
		}
		if p != "golang.org/x/sys/windows" {
			continue
		}
		switch {
		case im.Name == nil:
			names["windows"] = true
		case im.Name.Name == ".":
			return nil, fmt.Errorf("%s imports golang.org/x/sys/windows into its own scope", name)
		default:
			names[im.Name.Name] = true
		}
	}
	var found []string
	ast.Inspect(f, func(n ast.Node) bool {
		if sel, ok := n.(*ast.SelectorExpr); ok {
			if x, ok := sel.X.(*ast.Ident); ok && names[x.Name] && slices.Contains(overReads, sel.Sel.Name) {
				found = append(found, fmt.Sprintf("%s: %s.%s", fset.Position(sel.Pos()), x.Name, sel.Sel.Name))
			}
		}
		return true
	})
	return found, nil
}

// TestNoFileReadsADescriptorThroughXSysCopy holds every Go file of the module, test or not, to
// reading a security descriptor through secinfo_windows.go's procs, which copy it at its own
// length, and never through x/sys' GetSecurityInfo, GetNamedSecurityInfo,
// SecurityDescriptorFromString or BuildSecurityDescriptor, which read at least 40 bytes of it.
//
// What it costs when this fails: a read of a null access list's 20-byte descriptor, or a short
// owner's, reads past the system's allocation, and where that ends at a page's edge the program
// faults, on windows/arm64 above all.
func TestNoFileReadsADescriptorThroughXSysCopy(t *testing.T) {
	t.Parallel()
	err := filepath.WalkDir(".", func(path string, d fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return err
		case d.IsDir() && path != "." && (strings.HasPrefix(d.Name(), ".") || d.Name() == "testdata"):
			return filepath.SkipDir
		case d.IsDir() || !strings.HasSuffix(path, ".go"):
			return nil
		}
		src, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		found, err := overRead(path, src)
		if err != nil {
			return err
		}
		for _, at := range found {
			t.Errorf("%s reads a descriptor through x/sys' copy, which reads past a short one: read it through secinfo_windows.go's", at)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	// Each plant is a file that names one of the four; each must be found.
	for _, p := range []struct{ name, src string }{
		{"a call", "package p\nimport \"golang.org/x/sys/windows\"\nfunc f() { windows.GetSecurityInfo(0, 0, 0) }\n"},
		{"a call by name", "package p\nimport \"golang.org/x/sys/windows\"\nfunc f() { windows.GetNamedSecurityInfo(\"\", 0, 0) }\n"},
		{"a call from SDDL", "package p\nimport \"golang.org/x/sys/windows\"\nfunc f() { windows.SecurityDescriptorFromString(\"D:P\") }\n"},
		{"a descriptor built", "package p\nimport \"golang.org/x/sys/windows\"\nfunc f() { windows.BuildSecurityDescriptor(nil, nil, nil, nil, nil) }\n"},
		{"a function kept in a variable", "package p\nimport \"golang.org/x/sys/windows\"\nvar f = windows.GetSecurityInfo\n"},
		{"the package imported by another name", "package p\nimport w \"golang.org/x/sys/windows\"\nfunc f() { w.GetSecurityInfo(0, 0, 0) }\n"},
	} {
		if found, err := overRead("plant.go", []byte(p.src)); err != nil || len(found) != 1 {
			t.Errorf("%s: found %d, and want 1 (%v)", p.name, len(found), err)
		}
	}
	if _, err := overRead("plant.go", []byte("package p\nimport . \"golang.org/x/sys/windows\"\nfunc f() { GetSecurityInfo(0, 0, 0) }\n")); err == nil {
		t.Errorf("the package imported into the file's own scope: passed")
	}
	if found, err := overRead("plant.go", []byte("package p\nimport \"golang.org/x/sys/windows\"\nfunc f(sd *windows.SECURITY_DESCRIPTOR) { sd.Length() }\n")); err != nil || len(found) != 0 {
		t.Errorf("a descriptor's own Length: found %d, and want none (%v)", len(found), err)
	}
}
