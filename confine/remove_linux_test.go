//go:build linux

package confine

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A folder another process removes between RemoveAll's open of it, to be emptied, and the read of
// its names, while a folder is still found at its name, counts as removed: the read answers no
// such file or directory, RemoveAll and RemoveAllOwned answer nil, and the tree is gone. Two sweeps
// of one tree at once meet this on Linux, where an rmdir marks the folder dead, so a read of it
// answers ENOENT, a moment before its name goes; the step stands in for that moment by removing the
// folder opened and making an empty one at its name. Linux alone: macOS reads a folder removed
// since its open as empty, with no error, so it needs no fix and the row would prove nothing there,
// and on Windows a folder held open is delete-pending, and no folder can be made at its name.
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
			if depth := strings.Count(at, string(filepath.Separator)); opened <= depth {
				t.Errorf("%s: %d folders were opened, so %s was never swapped", what, opened, at)
			}
			if err != nil {
				t.Errorf("%s, with %s removed between its open and its read: %v, and want nil", what, at, err)
			}
			gone(t, dir, "tree")
			holds(t, dir, filepath.Join("real", "HEAD"), "head")
		}
	}
}
