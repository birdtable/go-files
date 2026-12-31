package write

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

// Replace gives the whole file at fresh the name file, over what is there, in one rename, so
// whoever opens file finds the old file or the new one, whole. It is File for content that is a
// file already: one another program wrote, or one too large to copy. fresh's own name is gone after
// it.
//
// file and fresh are two plain names in one folder, and neither may be a link, a folder or a pipe:
// none is followed or replaced, and file is looked at again once fresh is flushed, just before the
// rename. A missing file is fine, and fresh then takes the name. Two hard links of one file are
// refused, as a rename of one over the other leaves both and says nothing. Two names that differ
// only in case are refused as one, as Windows and macOS take them. fresh keeps its mode, its owner
// and its access list: nothing of the old file's is given to it.
//
// Without NoSync the bytes of fresh are flushed before the rename and the folder after it, on
// Windows by a rename written through to the disk, and a folder that would not flush is
// ErrNotDurable, with the new file in place. IfHolds refuses with ErrChanged an old file that holds
// anything else, or none, looking as it does for File. Every other Option, Mode and Shared among
// them, is refused with an error matching fs.ErrInvalid. A refusal, or any error but
// ErrNotDurable and a handle's that did not close, leaves both names as they were.
//
// fresh must be done being written, and this account must be able to read it. On Windows, where a
// file flushes only through a handle open to write, it must be able to write to it too unless
// NoSync, and a read-only fresh is made writable for that flush and read-only again after it. A
// file put at fresh while Replace runs is refused where it is seen: on Windows the rename goes by
// the handle of the file looked at, and on Unix by the name, so one put there between the last look
// and the rename is the one renamed. The folder is the caller's own to keep others out of.
//
// On Windows the rename over a file another process holds for a moment is tried again for about
// 635 ms, as File's is. A program that is running cannot be replaced there: that is Swap's.
func Replace(file, fresh string, opts ...Option) (err error) {
	if err := besideEachOther(file, fresh); err != nil {
		return fmt.Errorf("a replace of %s: %w", file, err)
	}
	o := settle(opts)
	if err := movesOnly("Replace", o); err != nil {
		return fmt.Errorf("a replace of %s: %w", file, err)
	}
	root, err := openFolder(filepath.Dir(file), file, o)
	if err != nil {
		return err
	}
	defer func() {
		if err = errors.Join(err, root.Close()); err != nil {
			err = fmt.Errorf("a replace of %s by %s: %w", file, fresh, err)
		}
	}()
	return replaceIn(root, filepath.Base(file), filepath.Base(fresh), o)
}

// replaceIn is Replace beneath its folder: the looks at both names, fresh's flush, and then the
// move File makes of its temp file (putInPlace), with fresh in that file's place.
func replaceIn(root *os.Root, file, fresh string, o options) (err error) {
	old, err := plain(root, file, "one is replaced")
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	first, err := looked(root, file, o)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, first.close()) }()
	held, mine, err := regular(root, fresh, o)
	if err != nil {
		return err
	}
	if old != nil && os.SameFile(old, mine) {
		err = fmt.Errorf("%s and %s are two names of one file, which a rename of one over the other leaves as they are: %w", file, fresh, fs.ErrInvalid)
	} else if err = freshFlushed(root, fresh, held, mine, o); err != nil {
		err = fmt.Errorf("the bytes of %s could not be flushed, so it was not put in place: %w", fresh, err)
	}
	if err != nil {
		return errors.Join(err, held.Close())
	}
	o.reached("flushed")
	// The flush of a large file is long, and a link or a folder put at file meanwhile is refused too.
	if _, err := plain(root, file, "one is replaced"); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return errors.Join(err, held.Close())
	}
	_, err = putInPlace(root, moved{fresh, held, mine.Mode().Perm()}, file, first, o)
	return err
}

// freshFlushed flushes the file held, which is the one at name, unless NoSync; under
// testing.Testing() alone, a test's flushFile answers in its place.
func freshFlushed(root *os.Root, name string, held *os.File, mine fs.FileInfo, o options) error {
	if o.noSync {
		return nil
	}
	if o.flushFile != nil && testing.Testing() {
		return o.flushFile(held)
	}
	return flushHeld(root, name, held, mine)
}
