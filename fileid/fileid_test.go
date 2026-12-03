package fileid_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/birdtable/go-files/fileid"
)

// open answers the ID of the file at path, which it opens and closes, so Windows lets the name be
// moved after.
func open(t *testing.T, path string) fileid.ID {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	id, err := fileid.Of(f)
	if cerr := f.Close(); cerr != nil {
		t.Fatal(cerr)
	}
	if err != nil {
		t.Fatalf("Of(%s): %v", path, err)
	}
	return id
}

// One file opened by two hard-link names gives one ID, and a file made at a name while the file
// that had it is still there, under its other names, gives another.
//
// What it costs when this fails: a program that keeps an ID to tell a file it saw before from a
// new one, as an index of files or a watch of a log does, reads one file under two names as two,
// or a file put in another's place as the one it saw.
func TestOfGivesOneFileOneIDUnderEachNameAndANewFileAnother(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	a, b := filepath.Join(dir, "a"), filepath.Join(dir, "b")
	if err := os.WriteFile(a, []byte("a"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(a, b); err != nil {
		t.Fatal(err)
	}
	first := open(t, a)
	if second := open(t, b); second != first {
		t.Errorf("one file gives %+v by a and %+v by its hard link b", first, second)
	}
	// The first file stays named, at b and old, so the system cannot give its ID to the new one.
	if err := os.Rename(a, filepath.Join(dir, "old")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(a, []byte("a"), 0o600); err != nil {
		t.Fatal(err)
	}
	if remade := open(t, a); remade == first {
		t.Errorf("a file made at a, the first still at b and old, gives the first's ID %+v", first)
	}
}

// Of refuses a nil file with os.ErrInvalid, and a closed one with an error that names it.
//
// What it costs when this fails: a program handed no file, or one already closed, is answered
// the zero ID, which every such file would share.
func TestOfRefusesANilOrClosedFile(t *testing.T) {
	t.Parallel()
	if id, err := fileid.Of(nil); !errors.Is(err, os.ErrInvalid) || id != (fileid.ID{}) {
		t.Errorf("Of(nil) gives %+v, %v, want os.ErrInvalid", id, err)
	}
	path := filepath.Join(t.TempDir(), "x")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	if id, err := fileid.Of(f); err == nil || id != (fileid.ID{}) {
		t.Errorf("Of of a closed file gives %+v, %v, want a refusal", id, err)
	}
}
