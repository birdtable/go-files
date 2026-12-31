package confine

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/windows"
)

// heldFolder is a folder holding s/a.txt and an empty folder p/d, opened as a root, a folder
// outside it, and the hook renameHeld calls, which runs change once, at stepHeld.
func heldFolder(t *testing.T, change func(dir, out string)) (*os.Root, string, string, func(string)) {
	t.Helper()
	out := t.TempDir()
	root, dir, hook := raced(t, map[string]func(string){stepHeld: func(dir string) { change(dir, out) }})
	must(t, os.MkdirAll(filepath.Join(dir, "p", "d"), 0o755))
	must(t, os.Mkdir(filepath.Join(dir, "s"), 0o755))
	must(t, os.WriteFile(filepath.Join(dir, "s", "a.txt"), []byte("a\n"), 0o644))
	return root, dir, out, hook
}

// A folder on the path of either name, or the source itself, cannot be moved out of the root
// between the hold and the rename, so no junction takes its place: each folder is held open with
// no share to delete. The move of s/a.txt to p/d/a.txt lands inside the root, and nothing lands
// outside it.
//
// What it costs when this fails: the rename is by handle, so a process that moves the held folder
// p/d outside the root at the right moment, and puts a junction where it was, has the file land in
// the folder it moved, outside the root, where no check of the junction sees it.
func TestOnWindowsAFolderHeldForARenameCannotBeMovedOut(t *testing.T) {
	t.Parallel()
	tried := 0
	for what, moved := range map[string]string{
		"the folder of to":         filepath.Join("p", "d"),
		"the folder above to's":    "p",
		"the folder of from":       "s",
		"the source being renamed": filepath.Join("s", "a.txt"),
	} {
		var outErr error
		root, dir, out, hook := heldFolder(t, func(dir, out string) {
			outErr = os.Rename(filepath.Join(dir, moved), filepath.Join(out, "taken"))
			if outErr == nil && moved != filepath.Join("s", "a.txt") {
				plantJunction(t, filepath.Join(out, "taken"), filepath.Join(dir, moved))
			}
		})
		err := renameHeld(root, filepath.Join("s", "a.txt"), filepath.Join("p", "d", "a.txt"), actMove, hook)
		if outErr == nil {
			t.Errorf("%s was moved out of the root while it was held", what)
		}
		if err != nil {
			t.Errorf("the rename, with %s tried: %v", what, err)
		}
		holds(t, dir, filepath.Join("p", "d", "a.txt"), "a\n")
		if left, err := os.ReadDir(out); err != nil || len(left) != 0 {
			t.Errorf("with %s tried, outside the root holds %v, %v", what, left, err)
		}
		tried++
	}
	if tried != 4 {
		t.Fatalf("tried %d of 4", tried)
	}
}

// A name made at to between the hold and the rename is refused with fs.ErrExist by the rename
// itself, and both files keep their bytes: the rename asks the system not to replace. It is so for
// RenameNoReplace and for RenameEntry.
//
// What it costs when this fails: a file another process made at to after the look is replaced, and
// lost, as a plain rename would.
func TestOnWindowsANameMadeAtToBeforeTheRenameIsNotReplaced(t *testing.T) {
	t.Parallel()
	for _, how := range []act{actMove, actEntry} {
		root, dir, _, hook := heldFolder(t, func(dir, _ string) {
			must(t, os.WriteFile(filepath.Join(dir, "p", "d", "a.txt"), []byte("other\n"), 0o644))
		})
		err := renameHeld(root, filepath.Join("s", "a.txt"), filepath.Join("p", "d", "a.txt"), how, hook)
		if !errors.Is(err, fs.ErrExist) || errors.Is(err, ErrOutside) {
			t.Errorf("act %d onto a name made since the look: %v, want fs.ErrExist", how, err)
		}
		holds(t, dir, filepath.Join("p", "d", "a.txt"), "other\n")
		holds(t, dir, filepath.Join("s", "a.txt"), "a\n")
	}
}

// A second name of the moved entry itself, made at to between the hold and the rename, in its own
// folder and in another, may not be refused by the system, ReplaceIfExists false or not: the answer
// is then nil, from is gone, and the entry is at to as it was. A refusal is fs.ErrExist, and leaves
// both names. It is so for a file under RenameNoReplace and RenameEntry, and for a link under
// RenameEntry, which alone moves one; and the entry's own name in another case may pass too. No other
// entry changes.
//
// What it costs when this fails: an entry loses its last name, a file its bytes with it, to a process
// that gives it another name at the wrong moment, or a move answers nil that was not made.
func TestOnWindowsASecondNameOfTheFileMadeAtToBeforeTheRenameKeepsTheFile(t *testing.T) {
	t.Parallel()
	for _, to := range []string{filepath.Join("s", "b.txt"), filepath.Join("p", "d", "a.txt")} {
		ontoSecondName(t, actMove, "file", to)
		ontoSecondName(t, actEntry, "file", to)
		ontoSecondName(t, actEntry, "link", to)
	}
	caseAlone(t, func(dir string) (err error) {
		root, err := os.OpenRoot(dir)
		must(t, err)
		defer closing(root, &err)
		top, err := root.Open(".")
		must(t, err)
		defer closing(top, &err)
		f, err := source(windows.Handle(top.Fd()), "a", actEntry)
		must(t, err)
		defer closing(f, &err)
		return moveTo(f.h, windows.Handle(top.Fd()), "a", "A")
	})
}

// ontoSecondName renames s\a.txt, of the kind given, to to, where a second name of it is made
// between the hold and the rename. Where the system makes no second name of a link, it says so in the
// log and holds nothing.
func ontoSecondName(t *testing.T, how act, kind, to string) {
	t.Helper()
	from, made := filepath.Join("s", "a.txt"), true
	root, dir, _, hook := heldFolder(t, func(dir, _ string) {
		err := os.Link(filepath.Join(dir, from), filepath.Join(dir, to))
		if kind == "link" && (err != nil || !ownName(filepath.Join(dir, from), filepath.Join(dir, to))) {
			t.Logf("the system made no second name %s of the link: %v", to, err)
			made = false
			return
		}
		must(t, err)
	})
	must(t, os.WriteFile(filepath.Join(dir, "other.txt"), []byte("other\n"), 0o644))
	must(t, os.Remove(filepath.Join(dir, from)))
	plantKind(t, kind, filepath.Join(dir, from))
	was := whatItIs(filepath.Join(dir, from))
	err := renameHeld(root, from, to, how, hook)
	if !made {
		return
	}
	t.Logf("act %d, a %s onto its own second name %s, made since the look: %v", how, kind, to, err)
	left := whatItIs(filepath.Join(dir, from))
	switch {
	case err == nil:
		if left != "" {
			t.Errorf("act %d answered nil for %s, and %s is still there: %s", how, to, from, left)
		}
	case errors.Is(err, fs.ErrExist) && !errors.Is(err, ErrOutside):
		if left != was {
			t.Errorf("act %d refused %s, and %s is now %q, was %q", how, to, from, left, was)
		}
	default:
		t.Errorf("act %d, a %s onto its own second name %s: %v, want nil or fs.ErrExist", how, kind, to, err)
	}
	if is := whatItIs(filepath.Join(dir, to)); is != was {
		t.Errorf("act %d, a %s onto its own second name %s: %v, and it is now %q, was %q", how, kind, to, err, is, was)
	}
	holds(t, dir, "other.txt", "other\n")
}

// The held folder of to, p/d, made a junction to a folder outside the root in place, between the
// hold and the rename, does not take the file outside: the rename is refused, or the file lands in
// p/d itself, and the folder outside stays empty. The folder is not moved, so its hold does not
// stop this: a handle opened with FILE_WRITE_ATTRIBUTES, an access no share mode checks, or with
// FILE_WRITE_DATA, which the hold shares, may set a mount point on an empty folder. The move's
// name is parsed from the held folder's handle, so it starts at that folder, and the test shows
// whether its reparse point is read again there.
//
// What it costs when this fails: a process that may write the attributes of an empty folder in
// the root has a rename into it land wherever the junction it sets leads, outside the root, with
// no reparse point seen at the hold.
func TestOnWindowsTheHeldFolderOfToMadeAJunctionInPlaceTakesNothingOutside(t *testing.T) {
	t.Parallel()
	tried := 0
	for what, access := range map[string]uint32{
		"FILE_WRITE_ATTRIBUTES": windows.FILE_WRITE_ATTRIBUTES,
		"FILE_WRITE_DATA":       windows.FILE_WRITE_DATA,
	} {
		var planted windows.Handle
		root, dir, out, hook := heldFolder(t, func(dir, out string) {
			name, err := windows.UTF16PtrFromString(filepath.Join(dir, "p", "d"))
			must(t, err)
			planted, err = windows.CreateFile(name, access,
				windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, nil, windows.OPEN_EXISTING,
				windows.FILE_FLAG_OPEN_REPARSE_POINT|windows.FILE_FLAG_BACKUP_SEMANTICS, 0)
			if err != nil {
				t.Fatalf("with %s, p/d could not be opened while it was held, so no junction was tried: %v", what, err)
			}
			if err := setMountPoint(t, planted, out); err != nil {
				t.Fatalf("with %s, p/d could not be made a junction while it was held, so the rename was not tried on one: %v", what, err)
			}
		})
		err := renameHeld(root, filepath.Join("s", "a.txt"), filepath.Join("p", "d", "a.txt"), actMove, hook)
		if left, rerr := os.ReadDir(out); rerr != nil || len(left) != 0 {
			t.Errorf("with %s, outside the root holds %v, %v, after the rename answered %v", what, left, rerr, err)
		}
		clearMountPoint(t, planted)
		must(t, windows.CloseHandle(planted))
		if err != nil {
			t.Logf("with %s, the rename was refused: %v", what, err)
			holds(t, dir, filepath.Join("s", "a.txt"), "a\n")
		} else {
			t.Logf("with %s, the rename landed in the held folder", what)
			holds(t, dir, filepath.Join("p", "d", "a.txt"), "a\n")
		}
		tried++
	}
	if tried != 2 {
		t.Fatalf("tried %d of 2", tried)
	}
}
