package confine

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// MkdirShared makes each missing folder of a name and answers the last as a root, in which a file
// made lands at the name, as Mkdir does; MkdirPrivate does the same.
//
// What it costs when this fails: a program that makes a shared folder or a private one by name
// writes its files somewhere else.
func TestMkdirSharedAndMkdirPrivateAnswerTheLastFolder(t *testing.T) {
	t.Parallel()
	for what, mk := range map[string]func(*os.Root, string) (*os.Root, error){"MkdirShared": MkdirShared, "MkdirPrivate": MkdirPrivate} {
		dir := t.TempDir()
		root := rootAt(t, dir)
		r, err := mk(root, filepath.Join("a", "b"))
		if err != nil {
			t.Fatalf("%s: %v", what, err)
		}
		f, err := r.Create("f")
		if err == nil {
			err = f.Close()
		}
		if err := errors.Join(err, r.Close()); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Lstat(filepath.Join(dir, "a", "b", "f")); err != nil {
			t.Errorf("%s: a file made in the answered root is not at a/b/f: %v", what, err)
		}
		again, err := mk(root, filepath.Join("a", "b"))
		if err != nil {
			t.Errorf("%s: a name whose folders are all there: %v", what, err)
		} else {
			again.Close()
		}
	}
}

// MkdirShared refuses what Mkdir refuses, each with ErrOutside: a name that is not clean, a link
// or a file at a component, and a folder holding something, or a link, swapped in for one it made,
// and nothing is made through the link or done to what was swapped in.
//
// What it costs when this fails: a folder meant for other accounts to read is made through a link
// another account planted, beside its secrets, or a folder of secrets renamed in at the name is
// answered as the shared folder and written into.
func TestMkdirSharedRefusesWhatMkdirRefuses(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	for _, d := range []string{"private", "beside"} {
		if err := os.MkdirAll(filepath.Join(dir, d), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, d, "x"), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "file"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	plantLink(t, "private", filepath.Join(dir, "link"))
	root := rootAt(t, dir)
	for _, name := range []string{filepath.Join("..", "up"), "a" + string(filepath.Separator) + ".." + string(filepath.Separator) + "b", filepath.Join("link", "new"), filepath.Join("file", "new")} {
		r, err := MkdirShared(root, name)
		if err == nil {
			r.Close()
		}
		if !errors.Is(err, ErrOutside) {
			t.Errorf("MkdirShared %s: %v, and want ErrOutside", name, err)
		}
	}
	if names := namesIn(filepath.Join(dir, "private")); !slices.Equal(names, []string{"x"}) {
		t.Errorf("private, behind the link, holds %q, and want only its own x", names)
	}
	for what, link := range map[string]bool{"a folder holding a file renamed in": false, "a link": true} {
		swapAtMadeFolder(t, dir, root, what, link)
	}
}

// swapAtMadeFolder is TestMkdirSharedRefusesWhatMkdirRefuses' row what: at the step after
// MkdirShared made a folder in dir, a link to private (link) or the folder beside, each holding x,
// is swapped in for it. Where the made folder is held at its name (Windows), nothing is swapped in:
// the folder made is answered, or, in the row that is not a link, a name is put in it and refused.
func swapAtMadeFolder(t *testing.T, dir string, root *os.Root, what string, link bool) {
	t.Helper()
	at := "renamed"
	if link {
		at = "linked"
	}
	made := filepath.Join(dir, at)
	done := false
	var removed, put error
	r, err := mkdirAs(root, filepath.Join(at, "deeper"), 0o755, inherits, func(step string) {
		if step != stepMadeFolder || done {
			return
		}
		done = true
		if removed = os.Remove(made); removed != nil {
			if !link && heldAtName(removed) {
				// Windows: the folder is held at its name, so a name is put in it instead.
				put = os.WriteFile(filepath.Join(made, "put"), []byte("y"), 0o600)
			}
			return
		}
		if link {
			plantLink(t, "private", made)
			return
		}
		if err := os.Rename(filepath.Join(dir, "beside"), made); err != nil {
			t.Fatal(err)
		}
	}, false)
	if err == nil {
		r.Close()
	}
	switch {
	case !done:
		t.Errorf("%s: MkdirShared never reached the step after a folder is made", what)
	case removed != nil && !heldAtName(removed):
		t.Fatalf("%s: remove the folder MkdirShared made: %v", what, removed)
	case removed != nil && !link:
		// Windows: the folder made is held at its name, and a name put in it before it is
		// judged is refused, read through the make's own handle.
		if put != nil {
			t.Fatalf("%s: put a name in the folder MkdirShared made: %v", what, put)
		}
		if !errors.Is(err, ErrNotEmpty) || !errors.Is(err, ErrOutside) {
			t.Errorf("%s: the folder MkdirShared made, held, with a name put in it: %v, and want ErrNotEmpty and ErrOutside", what, err)
		}
		if names := namesIn(made); !slices.Equal(names, []string{"put"}) {
			t.Errorf("%s: the folder MkdirShared made, with a name put in it, holds %q, and want only put: nothing is done to it", what, names)
		}
	case removed != nil:
		// Windows: the make's own handle, held while the folder is judged, shares no delete, so
		// nothing can be swapped in, and the folder made is answered.
		if err != nil {
			t.Errorf("%s: the folder MkdirShared made was held at its name: %v, and want it answered", what, err)
		}
		if names := namesIn(made); !slices.Equal(names, []string{"deeper"}) {
			t.Errorf("%s: the folder MkdirShared made holds %q, and want only deeper", what, names)
		}
	case sharedMakeHolds:
		t.Errorf("%s: the folder MkdirShared made was removed from its name while it was judged, and want it held", what)
	case !errors.Is(err, ErrOutside):
		t.Errorf("%s swapped in for a folder MkdirShared made: %v, and want ErrOutside", what, err)
	}
	held := made
	if removed != nil {
		held = filepath.Join(dir, "beside")
	}
	if link {
		held = filepath.Join(dir, "private")
	}
	if names := namesIn(held); !slices.Equal(names, []string{"x"}) {
		t.Errorf("%s swapped in: %s holds %q, and want only its own x", what, held, names)
	}
}

// What into judges of a folder it made and holds the make's handle to is that handle, and the
// folder opened by name must be the very folder held: another is refused with ErrOutside, and is
// not judged.
//
// What it costs when this fails: where the hold is lost, or a system's make holds a handle that
// does not keep the folder at its name, a folder swapped in at the name is judged by the make's
// handle, which passes, and is answered.
func TestAFolderOpenedByNameMustBeTheOneTheMakeHolds(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	for _, d := range []string{"made", "swapped"} {
		if err := os.Mkdir(filepath.Join(dir, d), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	open := func(name string) (*os.File, fs.FileInfo) {
		f, err := os.Open(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { f.Close() })
		look, err := f.Stat()
		if err != nil {
			t.Fatal(err)
		}
		return f, look
	}
	kept, keptLook := open("made")
	f, look := open("swapped")
	if judged, _, err := madeHeld(f, look, kept, "made"); !errors.Is(err, ErrOutside) || judged != nil {
		t.Errorf("a folder opened by name that is not the one the make holds: judged %v, %v, and want ErrOutside", judged, err)
	}
	f, look = open("made")
	judged, judgedLook, err := madeHeld(f, look, kept, "made")
	if err != nil || judged != kept || !os.SameFile(judgedLook, keptLook) {
		t.Errorf("the folder the make holds, opened by name: judged %v, %v, and want the make's own handle", judged, err)
	}
	if judged, _, err := madeHeld(f, look, nil, "made"); err != nil || judged != f {
		t.Errorf("a make that holds nothing: judged %v, %v, and want the folder opened by name", judged, err)
	}
}
