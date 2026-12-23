//go:build unix || windows

package appdirs

import (
	"crypto/rand"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// heldBelow fails t unless r holds a file right below dir and one deeper, and neither dir itself nor
// a file of a folder whose name only starts as dir's does.
func heldBelow(t *testing.T, r Roots, dir string) {
	t.Helper()
	for p, want := range map[string]bool{
		filepath.Join(dir, "x"):                 true,
		filepath.Join(dir, "a", "b", "x"):       true,
		dir:                                     false,
		dir + string(filepath.Separator):        false,
		filepath.Join(dir+"foo", "x"):           false,
		filepath.Join(filepath.Dir(dir), "x"):   false,
		filepath.Join(dir, "a") + "/../../x":    false,
		filepath.Join(dir, "a") + "/.././b/./x": true,
	} {
		if got := r.Holds(p); got != want {
			t.Errorf("Holds(%s) = %v, and want %v, with the folder %s in %q", p, got, want, dir, r.dirs)
		}
	}
}

// A file below a folder of Roots is held by the folder's name as written, through a link, and by the
// name its links resolve to; the folder itself, and a sibling whose name only starts the same, are
// not. A folder that is not there is held as written.
//
// What it costs when this fails: a program that reports or refuses a path in a temp folder misses
// one spelled the other way, or takes a folder that is no temp folder for one.
func TestRootsHoldAFileInEachSpellingAndNoSiblingOfTheSameStart(t *testing.T) {
	t.Parallel()
	b := testDir(t)
	folder(t, filepath.Join(b, "to"))
	real := folder(t, filepath.Join(b, "to", "real"))
	at := filepath.Join(b, "at")
	link(t, at, real)
	r := rootsOf(at)
	heldBelow(t, r, at)
	heldBelow(t, r, real)
	gone := filepath.Join(b, "not", "there")
	heldBelow(t, rootsOf(gone), gone)
}

// TempRoots holds a file below os.TempDir, as this process is told it, there or not, and one below
// each of the system's own temp folders, whatever the variables say.
//
// What it costs when this fails: a path in the temp folder the program itself uses reads as one that
// is kept.
func TestTempRootsHoldsTheTempFolderAndTheSystemsOwn(t *testing.T) { //nolint:paralleltest // serial: sets TMPDIR and TMP, the process environment
	b := testDir(t)
	real := folder(t, filepath.Join(b, "real"))
	at := filepath.Join(b, "at")
	link(t, at, real)
	// A folder that is not there, at the top of the volume: on Unix the test's own are below /tmp or
	// /var/folders, which hold them whatever os.TempDir is.
	away := filepath.Join(filepath.VolumeName(b)+string(filepath.Separator), "go-files-no-such-"+rand.Text(), "T")
	for _, told := range []string{at, away} {
		t.Setenv("TMPDIR", told) // serial: the process environment, which os.TempDir reads
		t.Setenv("TMP", told)
		if got := os.TempDir(); got != told {
			t.Fatalf("os.TempDir = %s with the variables set to %s, so the row says nothing", got, told)
		}
		r := TempRoots()
		held := append([]string{told}, systemTemps()...)
		if told == at {
			held = append(held, real)
		}
		if len(held) < 2 {
			t.Fatal("the system names no temp folder of its own, so the row says nothing of one")
		}
		for _, dir := range held {
			if p := filepath.Join(dir, "x"); !r.Holds(p) {
				t.Errorf("os.TempDir %s: Holds(%s) = false, with %q", told, p, r.dirs)
			}
			if !slices.ContainsFunc(r.dirs, func(d string) bool { return sameText(d, dir) }) {
				t.Errorf("os.TempDir %s: the folders are %q, and want %s among them", told, r.dirs, dir)
			}
		}
	}
}

// A relative path and an empty one are held by nothing, a relative folder is left out, and the zero
// Roots holds nothing.
//
// What it costs when this fails: a path whose place hangs on the working folder is said to be in a
// temp folder, or every path is, below a root that is empty.
func TestRootsHoldNoRelativePathAndTheZeroRootsNothing(t *testing.T) {
	t.Parallel()
	b := t.TempDir()
	r := rootsOf(b)
	for _, p := range []string{"", ".", "x", filepath.Join("..", "x"), filepath.Base(b)} {
		if r.Holds(p) {
			t.Errorf("Holds(%q) = true, and want false of a path that is not absolute", p)
		}
	}
	if got := rootsOf("", ".", "tmp"); len(got.dirs) != 0 {
		t.Errorf("the folders of relative names = %q, and want none", got.dirs)
	}
	if p := filepath.Join(b, "x"); (Roots{}).Holds(p) {
		t.Errorf("the zero Roots holds %s, and want nothing held", p)
	}
}

// Holds answers the same once the folder, and the link that led to it, are gone, as it reads no disk.
//
// What it costs when this fails: a report written after a run's temp folder is removed calls the
// run's files kept ones.
func TestHoldsAnswersTheSameOnceTheFolderIsGone(t *testing.T) {
	t.Parallel()
	b := testDir(t)
	real := folder(t, filepath.Join(b, "real"))
	at := filepath.Join(b, "at")
	link(t, at, real)
	r := rootsOf(at)
	for _, p := range []string{at, real} {
		if err := os.Remove(p); err != nil {
			t.Fatal(err)
		}
		absent(t, p)
	}
	heldBelow(t, r, at)
	heldBelow(t, r, real)
}

// Dirs lists each folder Holds answers by, in the order given, as written and as its links resolve,
// each spelling once, and one not there as written; a file below each entry is held. The zero Roots
// lists none.
//
// What it costs when this fails: a report of what counts as temporary leaves out a folder Holds
// answers by, or names one it does not.
func TestDirsListsEachFolderHoldsAnswersBy(t *testing.T) {
	t.Parallel()
	b := testDir(t)
	real := folder(t, filepath.Join(b, "real"))
	at := filepath.Join(b, "at")
	link(t, at, real)
	gone := filepath.Join(b, "not", "there")
	r := rootsOf(gone, at, real, gone)
	got := r.Dirs()
	last := -1
	for _, want := range []string{gone, at, real} {
		i := slices.IndexFunc(got, func(d string) bool { return sameText(d, want) })
		if i <= last {
			t.Errorf("Dirs = %q, and want %s in it, in the order found", got, want)
		}
		last = i
	}
	for i, dir := range got {
		if slices.Contains(got[:i], dir) {
			t.Errorf("Dirs = %q, with %s twice", got, dir)
		}
		if p := filepath.Join(dir, "x"); !r.Holds(p) {
			t.Errorf("Holds(%s) = false, with %s in Dirs", p, dir)
		}
	}
	if got := (Roots{}).Dirs(); len(got) != 0 {
		t.Errorf("the zero Roots' Dirs = %q, and want none", got)
	}
}

// What a caller writes into the slice Dirs gave changes neither Holds nor the next Dirs.
//
// What it costs when this fails: a program that sorts or shortens the list for its report changes
// which paths the same Roots holds afterwards.
func TestDirsIsTheCallersOwnSlice(t *testing.T) {
	t.Parallel()
	dir := filepath.Join(t.TempDir(), "not-there")
	r := rootsOf(dir)
	want := r.Dirs()
	if len(want) == 0 {
		t.Fatalf("Dirs of %s is empty, so the test says nothing", dir)
	}
	got := r.Dirs()
	clear(got)
	_ = append(got[:0], "changed")
	if again := r.Dirs(); !slices.Equal(again, want) {
		t.Errorf("Dirs = %q once the first slice was changed, and want %q", again, want)
	}
	if p := filepath.Join(dir, "x"); !r.Holds(p) {
		t.Errorf("Holds(%s) = false once the slice of Dirs was changed", p)
	}
}
