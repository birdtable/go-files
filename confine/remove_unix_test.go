//go:build unix

package confine

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The folder of a name, swapped between its open and its open as a root, is refused by both with
// ErrOutside, and the folder swapped in keeps its file. On Windows the folder is held open with no
// share to delete, so the rename itself is refused there.
//
// What it costs when this fails: the removal is made in a folder other than the one walked, which
// a process renamed in at the right moment.
func TestRemoveRefusesAFolderSwappedBeforeItIsOpenedAsARoot(t *testing.T) {
	t.Parallel()
	for what, call := range map[string]func(*os.Root, string, func(string)) error{"Remove": remove,
		"RemoveAll":      func(r *os.Root, n string, f func(string)) error { return removeAll(r, n, f, noOwner) },
		"RemoveAllOwned": func(r *os.Root, n string, f func(string)) error { return removeAll(r, n, f, os.Geteuid()) }} {
		root, dir := removeFolder(t)
		done := false
		err := call(root, filepath.Join("tree", "a.txt"), func(step string) {
			if step != stepOpenedFolder || done {
				return
			}
			done = true
			must(t, os.Rename(filepath.Join(dir, "tree"), filepath.Join(dir, "aside")))
			must(t, os.Rename(filepath.Join(dir, "full"), filepath.Join(dir, "tree")))
		})
		if !done || !errors.Is(err, ErrOutside) {
			t.Errorf("%s, with the folder swapped before its open as a root (reached %v): %v, and want ErrOutside", what, done, err)
		}
		holds(t, dir, filepath.Join("tree", "a.txt"), "a")
		holds(t, dir, filepath.Join("aside", "a.txt"), "a")
	}
}

// A folder another process removes between RemoveAll's open of it, to be emptied, and the read of
// its names, while a folder is still found at its name, counts as removed: the read answers no
// such file or directory, RemoveAll and RemoveAllOwned answer nil, and the tree is gone. Two sweeps
// of one tree at once meet this on Linux, where an rmdir marks the folder dead, so a read of it
// answers ENOENT, a moment before its name goes; the step stands in for that moment by removing the
// folder opened and making an empty one at its name. Unix alone: on Windows a folder held open is
// delete-pending, and no folder can be made at its name until the handle closes.
//
// What it costs when this fails: a sweep that meets a tree another sweep is removing fails with
// readdirent's no such file or directory, though nothing it was asked to remove is left.
func TestRemoveAllCountsAFolderRemovedBetweenItsOpenAndItsRead(t *testing.T) {
	t.Parallel()
	for what, owner := range map[string]int{"RemoveAll": noOwner, "RemoveAllOwned": os.Geteuid()} {
		for _, at := range []string{"tree", filepath.Join("tree", "sub"), filepath.Join("tree", "sub", "deeper")} {
			root, dir := removeFolder(t)
			opened := 0
			err := removeAll(root, "tree", func(step string) {
				if step != stepOpened {
					return
				}
				opened++
				if opened == 1+strings.Count(at, string(filepath.Separator)) {
					must(t, os.RemoveAll(filepath.Join(dir, at)))
					must(t, os.Mkdir(filepath.Join(dir, at), 0o755))
				}
			}, owner)
			if err != nil {
				t.Errorf("%s, with %s removed between its open and its read: %v, and want nil", what, at, err)
			}
			gone(t, dir, "tree")
			holds(t, dir, filepath.Join("real", "HEAD"), "head")
		}
	}
}
