package confine_test

import (
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"testing"

	"github.com/birdtable/go-files/confine"
)

// On Windows RenameEntry moves a junction to a folder, one whose folder is gone, and a reparse point
// that is neither a link nor a junction, each as itself: the new name reads as the same junction
// with the same target, the old name is gone, and what it leads to is not touched. A name a junction
// has is refused with fs.ErrExist, and a junction on the way to either name with ErrOutside.
//
// What it costs when this fails: a junction any account may plant has a program move the folder it
// leads to, or move an entry into that folder, outside the root.
func TestOnWindowsRenameEntryMovesAJunctionAsItself(t *testing.T) {
	t.Parallel()
	root, dir := plainFolder(t)
	out := t.TempDir()
	if err := os.WriteFile(filepath.Join(out, "kept.txt"), []byte("kept\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	outside := entries(t, out)
	gone := filepath.Join(dir, "gone")
	if err := os.Mkdir(gone, 0o755); err != nil {
		t.Fatal(err)
	}
	plantJunction(t, filepath.Join(dir, "real"), filepath.Join(dir, "state"))
	plantJunction(t, out, filepath.Join(dir, "away"))
	plantJunction(t, gone, filepath.Join(dir, "dangling"))
	if err := os.Remove(gone); err != nil {
		t.Fatal(err)
	}
	names := []string{"state", "away", "dangling"}
	if err := confine.PlantOtherReparse(filepath.Join(dir, "other")); err != nil {
		t.Logf("this system sets no other reparse point, so none is moved: %v", err)
	} else {
		names = append(names, "other")
	}

	before := entries(t, dir)
	for _, from := range []string{"beside.txt", "away", "real"} {
		for _, to := range names {
			if err := confine.RenameEntry(root, from, to); !errors.Is(err, fs.ErrExist) || errors.Is(err, confine.ErrOutside) {
				t.Errorf("RenameEntry(%s, %s): %v, want fs.ErrExist", from, to, err)
			}
		}
	}
	refusedAt(t, "RenameEntry(state/HEAD, moved)", confine.RenameEntry(root, filepath.Join("state", "HEAD"), "moved"), "state")
	refusedAt(t, "RenameEntry(beside.txt, away/moved)", confine.RenameEntry(root, "beside.txt", filepath.Join("away", "moved")), "away")
	if got := entries(t, dir); !maps.Equal(got, before) {
		t.Errorf("after the refusals the folder holds %q, want %q", got, before)
	}

	tried := 0
	for _, name := range names {
		was, err := os.Lstat(filepath.Join(dir, name))
		if err != nil || was.Mode()&fs.ModeIrregular == 0 {
			t.Fatalf("%s is %v, %v, want a reparse point", name, was, err)
		}
		movedEntry(t, root, dir, name, "aside-"+name)
		movedEntry(t, root, dir, "aside-"+name, filepath.Join("deep", name))
		if is, err := os.Lstat(filepath.Join(dir, "deep", name)); err != nil || is.Mode() != was.Mode() {
			t.Errorf("deep/%s is %v, %v, want %v", name, is, err, was.Mode())
		}
		tried++
	}
	if tried < 3 {
		t.Fatalf("moved %d entries, want 3 junctions at least", tried)
	}
	unchanged(t, dir)
	if got := entries(t, out); !maps.Equal(got, outside) {
		t.Errorf("the folder the junction leads to holds %q, want %q", got, outside)
	}
}
