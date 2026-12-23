//go:build unix || windows

package appdirs

import (
	"errors"
	"maps"
	"os"
	"slices"
	"testing"
)

// HereWith asks its reader for no name outside Vars, in either layout, with the home alone set and
// with each variable set, and Vars names no variable twice. Each kind's row runs on every system,
// on vars and hereWith; the last row is the exported pair on this system.
//
// What it costs when this fails: a test that clears each of Vars before it starts a program leaves
// one the program reads, and the program keeps its files in the folders of the person who runs the
// tests.
func TestHereWithReadsNoVariableOutsideVars(t *testing.T) {
	t.Parallel()
	check := func(what, key, value string, names []string, call func(Layout, func(string) string) (Folders, error)) {
		if s := slices.Sorted(slices.Values(names)); len(s) == 0 || len(slices.Compact(s)) != len(names) {
			t.Errorf("%s: Vars = %q, and want each name once", what, names)
		}
		for _, layout := range []Layout{XDG, Native} {
			for _, others := range []string{"", value} { // an empty home would end the call before any other read
				_, err := call(layout, func(name string) string {
					if !slices.Contains(names, name) {
						t.Errorf("%s, layout %d: HereWith reads %s, and Vars = %q", what, layout, name, names)
					}
					if name == key {
						return value
					}
					return others
				})
				if err != nil && (others != "" || !errors.Is(err, ErrRun)) {
					t.Errorf("%s, layout %d, the other variables %q: %v, so the row says nothing", what, layout, others, err)
				}
			}
		}
	}
	for _, s := range []struct {
		what, key, value string
		k                kind
	}{
		{"windows", "USERPROFILE", `C:\fresh`, windowsKind},
		{"darwin", "HOME", "/fresh", darwinKind},
		{"xdg", "HOME", "/fresh", xdgKind},
	} {
		check(s.what, s.key, s.value, vars(s.k), func(layout Layout, env func(string) string) (Folders, error) {
			return hereWith(s.k, s.key, "app", layout, env)
		})
	}
	check("this system", HomeVar, t.TempDir(), Vars(), func(layout Layout, env func(string) string) (Folders, error) {
		return HereWith("app", layout, env)
	})
}

// Each name of Vars, set alone to another folder, moves something: a folder HereWith gives in one
// layout, beside a home that is set, or else os.TempDir, which Temp makes its folder in. A name the
// system reads the temp folder from moves it, and is in Vars, and the first of two in Vars wins.
//
// What it costs when this fails: a test sets a variable that moves nothing and believes the
// program's folders are its own, or does not set one that moves the temp folder.
func TestEachOfVarsMovesAFolderOrTheTempFolder(t *testing.T) {
	names := Vars()
	base := map[string]string{HomeVar: t.TempDir()}
	moves := func(name string) bool {
		env := maps.Clone(base)
		env[name] = t.TempDir()
		for _, layout := range []Layout{XDG, Native} {
			was, werr := HereWith("app", layout, envOf(base))
			is, err := HereWith("app", layout, envOf(env))
			if werr != nil && !errors.Is(werr, ErrRun) || err != nil && !errors.Is(err, ErrRun) {
				t.Fatalf("layout %d, %s set: %v, %v", layout, name, werr, err)
			}
			if was != is {
				return true
			}
		}
		return false
	}
	all := []string{"TMPDIR", "TMP", "TEMP"}
	unset := func() {
		for _, name := range all {
			if err := os.Unsetenv(name); err != nil {
				t.Fatal(err)
			}
		}
	}
	for _, name := range all {
		t.Setenv(name, "") // serial: the process environment, which os.TempDir reads; put back at the end
	}
	var temps []string
	for _, name := range all {
		unset()
		dir := t.TempDir()
		t.Setenv(name, dir)
		if os.TempDir() == dir {
			temps = append(temps, name)
		}
	}
	if len(temps) == 0 {
		t.Fatalf("none of %q moves os.TempDir, so no row on the temp folder says anything", all)
	}
	for _, name := range temps {
		if !slices.Contains(names, name) {
			t.Errorf("%s moves os.TempDir, and Vars = %q", name, names)
		}
	}
	for _, name := range names {
		if !slices.Contains(temps, name) && !moves(name) {
			t.Errorf("%s of Vars moves no folder HereWith gives, in either layout, and not os.TempDir", name)
		}
	}
	first := slices.IndexFunc(names, func(name string) bool { return slices.Contains(temps, name) })
	if first < 0 {
		return // each is an error above
	}
	want := t.TempDir()
	for _, name := range temps {
		t.Setenv(name, t.TempDir())
	}
	t.Setenv(names[first], want)
	if got := os.TempDir(); got != want {
		t.Errorf("each of %q set: os.TempDir = %s, and want %s, which %s names, the first of them in Vars", temps, got, want, names[first])
	}
}

// Vars answers a slice of the caller's own, the home's variable first and in the same order at each
// call, and nil on a system For names no folders for.
//
// What it costs when this fails: a caller that adds its own names to the slice, or sorts it, changes
// what the next caller in the program is handed.
func TestVarsIsANewSliceEachTime(t *testing.T) {
	t.Parallel()
	a := Vars()
	want := slices.Clone(a)
	if len(a) == 0 || a[0] != HomeVar {
		t.Fatalf("Vars = %q, and want HomeVar, %s, first", a, HomeVar)
	}
	a[0] = "CHANGED"
	if got := Vars(); !slices.Equal(got, want) {
		t.Errorf("Vars, its last answer written to = %q, and want %q", got, want)
	}
	if got := vars(noKind); got != nil {
		t.Errorf("vars on a system For names no folders for = %q, and want nil", got)
	}
}
