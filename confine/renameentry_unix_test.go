//go:build linux || darwin

package confine_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/birdtable/go-files/confine"
	"github.com/birdtable/go-files/filestest"
)

// RenameEntry moves a named pipe and a link to one, neither opened, as an open of a pipe with no
// writer would wait, and refuses a name a pipe has with fs.ErrExist.
//
// What it costs when this fails: a pipe left in a folder stops the program that sets it aside for
// as long as nobody writes to it.
func TestRenameEntryMovesAPipeAndALinkToOneUnopened(t *testing.T) {
	t.Parallel()
	root, dir := plainFolder(t)
	filestest.Pipe(t, filepath.Join(dir, "pipe"), 0o600)
	plantLink(t, "pipe", filepath.Join(dir, "link"))
	if err := confine.RenameEntry(root, "beside.txt", "pipe"); !errors.Is(err, fs.ErrExist) || errors.Is(err, confine.ErrOutside) {
		t.Errorf("RenameEntry onto a pipe: %v, want fs.ErrExist", err)
	}
	movedEntry(t, root, dir, "link", "aside-link")
	movedEntry(t, root, dir, "pipe", filepath.Join("deep", "pipe"))
	if info, err := os.Lstat(filepath.Join(dir, "deep", "pipe")); err != nil || info.Mode().Type() != fs.ModeNamedPipe {
		t.Errorf("deep/pipe is %v, %v, want the pipe", info, err)
	}
}
