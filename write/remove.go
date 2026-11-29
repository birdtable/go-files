package write

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

// RemoveIn removes the file at name beneath root only while it holds holds, by its SHA-256, so a
// file changed since it was looked at stays. A file that holds anything else, or is not there, is
// refused with ErrChanged, as PutBackIn refuses one; a link, a folder or a pipe at the name is
// refused, never followed, and not as ErrChanged, as IfHolds refuses one; a name root refuses is
// refused with its error, as FileIn's is. NoSync alone is taken: without it the folder is flushed
// after the removal, and a flush that fails says the file is removed, matching ErrNotDurable. Any
// other Option is refused, matching fs.ErrInvalid, before anything is opened.
//
// On Unix the file is opened once a look finds a plain file, and only where the descriptor is
// that same file; it is hashed through the descriptor, held open, and looked at again just before
// its unlinkat, which must find the same file (device and inode) with the change time and size it
// had once opened, so a write through any descriptor since is refused. A write of the same size
// within one tick of the file system's clock after the open keeps the change time, and is not
// seen. Unix removes by name alone, so a file, or an empty folder, put at the name between that
// last look and the unlinkat is removed in its place: that window is left. On Windows the file is
// opened beneath its folder with DELETE, following no reparse point and sharing read alone, so no
// writer, rename or removal reaches it while it is held; it is hashed through that handle and
// removed by its delete disposition, so the file hashed is the file removed.
func RemoveIn(root *os.Root, name string, holds [sha256.Size]byte, opts ...Option) error {
	o := settle(opts)
	err := removeTakes(o)
	if err == nil {
		err = rootOnPipes(root, name)
	}
	if err == nil {
		err = named(root, name)
	}
	if err == nil {
		err = removeHeld(root, name, holds, o)
	}
	if err == nil && !o.noSync {
		flush := syncFolder
		if o.flush != nil && testing.Testing() {
			flush = o.flush
		}
		if ferr := flush(root, filepath.Dir(name)); ferr != nil {
			err = fmt.Errorf("is removed, but %w: %w", ErrNotDurable, ferr)
		}
	}
	if err != nil {
		return fmt.Errorf("%s beneath %s: %w", name, root.Name(), err)
	}
	return nil
}

// removeTakes refuses every Option but NoSync; the tests' seams set no field it checks.
func removeTakes(o options) error {
	if o.modeSet || o.shared || o.keepMode || o.keepOwner || o.uid != -1 || o.gid != -1 || o.noReplace || o.gone || o.runnable || o.check != nil || o.holds != nil {
		return fmt.Errorf("RemoveIn takes NoSync alone: it removes a file and writes none: %w", fs.ErrInvalid)
	}
	return nil
}

// digestOf is the SHA-256 of what r gives until io.EOF.
func digestOf(r io.Reader) ([sha256.Size]byte, error) {
	h := sha256.New()
	_, err := io.Copy(h, r)
	return [sha256.Size]byte(h.Sum(nil)), err
}

// missing is err, a look's or an open's, as ErrChanged where nothing is at the name.
func missing(err error) error {
	if errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("%w: %w", ErrChanged, err)
	}
	return err
}
