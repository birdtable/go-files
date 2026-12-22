package confine

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
)

const (
	opRemove = "remove"

	stepLooked   = "between the look at a folder and its open, to empty it"
	stepRemoving = "between the look at a name, and a folder's emptying, and its remove"
	stepTried    = "between a remove refused and the look that tells its name going from a refusal"
	stepRefused  = "between a look refused and the look again that tells a name gone from a refusal"
	stepOpened   = "between a folder's open, to empty it, and the read of its names"
	stepWaiting  = "between a folder's removal refused, every name left in it going, and its next try, if the window has one"
)

// errGoing is the remove of a name another process removed first and still held open, as deniedGone
// finds it: nothing is there to remove, and nothing refused this account. It holds no denial, so
// it matches fs.ErrNotExist alone, and retried does not try it again.
var errGoing = fmt.Errorf("another process removed it, and still held it open when this removal was tried: %w, %w", fs.ErrNotExist, fs.ErrPermission)

// Remove removes name in root, a file, a link or an empty folder, with no link followed at any
// component before the last. A link or junction at the last is removed as the link itself, and
// what it leads to is left. A name that is not there matches fs.ErrNotExist, and a folder that
// holds anything is refused with the system's own error, and nothing in it is removed.
//
// It refuses, with an error matching ErrOutside, and before anything is removed: a name that is
// not clean and local, as Local gives one, or is the root itself; a link, junction or other
// reparse point at any component before the last; and on Windows a name with a component that
// ends in a dot or a space, as the renames refuse it. The folder the last component is in is
// opened as Open opens it, and held, as a root of its own, to be that folder, so the removal is
// made in it wherever a swap has since moved it.
//
// On Windows a removal refused with a sharing violation or a denial, as a file another process
// holds open answers, is tried again for about 635 ms, the window write.File's rename takes, and
// a file with the read-only attribute is removed. Past the window the system's error is returned
// in an *fs.PathError, and matches fs.ErrPermission. Nothing else here refuses the removal of a
// held file, so it is tried once. The window is a fact of the system, and takes no option.
//
// On Windows a name another process removed and still holds open, which is delete-pending, counts
// as not there: the error matches fs.ErrNotExist and not fs.ErrPermission, at once, with no wait.
// It is never nil, as this call removed nothing. The name is not free yet: until that process lets
// go, making a file or folder at it can still be refused.
func Remove(root *os.Root, name string) error {
	return remove(root, name, func(string) {})
}

// remove is Remove, with reached run at each step a test swaps a folder at.
func remove(root *os.Root, name string, reached func(step string)) (err error) {
	in, part, err := folderOfName(root, name, reached)
	if err != nil {
		return err
	}
	defer closing(in, &err)
	return removeName(in, part, filepath.ToSlash(name), reached, false, func() bool { return false })
}

// RemoveAll removes name in root and everything beneath it, under Remove's refusals of the name.
// A link or junction met in the tree is removed as the link, never walked into. A folder in the
// tree is opened as the walk opens one, and refused, matching ErrOutside, unless it is the folder
// looked at, or nothing is there when it is looked at once more by its name. A name that is not
// there, or that another process removes during the walk, counts as removed, as os.RemoveAll
// counts it; on Windows so does a name another process removed and still holds open, which is
// delete-pending, and one gone by the time its denial is looked into, as goneAt tells them apart
// from every other denial. On Windows a folder whose names left are all delete-pending is not empty
// until their handles close, so its removal is tried again for about 10.2 s (waits of 5 ms and
// twice as long up to 5120 ms) while it holds no other name, or is gone, and past that refused
// with the system's own error; one that holds any other name, or another folder in its place, is
// refused at once. Each name is removed as Remove removes one, so on Windows each has its own window.
// The first error ends it and is returned, and what was removed before it stays removed.
func RemoveAll(root *os.Root, name string) error {
	return removeAll(root, name, func(string) {}, noOwner)
}

// RemoveAllOwned is RemoveAll for a tree the caller made and owns, as a run's own home is, that a
// program in it may have left read-only. On Unix each folder of the tree that this account owns,
// by its effective uid, and that lacks its owner's write bit is given it (u+w), by fchmod on the
// folder opened and held to be the folder looked at, before it is emptied; no other bit changes. A
// folder without its owner's search or read bit keeps its mode and is the system's refusal, as
// RemoveAll's is. A folder another account owns keeps its mode and is removed as RemoveAll removes
// it. A link in the tree is never followed and never changed, and a folder swapped in is refused,
// matching ErrOutside, before its mode is touched, unless nothing is there when it is looked at once
// more, as RemoveAll says. On Windows it is RemoveAll, which removes a file
// or folder with the read-only attribute already. The folder name is in is not changed, and the
// first error ends it, leaving each folder given the bit before it with it.
func RemoveAllOwned(root *os.Root, name string) error {
	return removeAll(root, name, func(string) {}, os.Geteuid())
}

// noOwner is the owner RemoveAll changes the mode of no folder for.
const noOwner = -1

// removeAll is RemoveAll, with reached run at each step a test swaps a folder at, and the write bit
// given to each folder owner owns that lacks it (none for noOwner).
func removeAll(root *os.Root, name string, reached func(step string), owner int) (err error) {
	in, part, err := folderOfName(root, name, reached)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer closing(in, &err)
	return removeTree(in, part, filepath.ToSlash(name), reached, owner)
}

// closing closes c into err, joined to what err holds. It is built on every system, as the
// removes are.
func closing(c io.Closer, err *error) { *err = errors.Join(*err, c.Close()) }

// folderOfName refuses name as Remove's doc says, and answers the folder its last component is in,
// opened by into as Mkdir opens one, and that component.
func folderOfName(root *os.Root, name string, reached func(step string)) (*os.Root, string, error) {
	if err := refusedName(opRemove, name); err != nil {
		return nil, "", err
	}
	if err := rootOnPipes(root, name); err != nil {
		return nil, "", err
	}
	dir := filepath.Dir(name)
	if dir == "." {
		in, err := root.OpenRoot(".")
		return in, name, err
	}
	in, err := into(root, dir, filepath.ToSlash(dir), false, walk{reached: reached})
	return in, filepath.Base(name), err
}

// removeName removes part in dir, by os.Root's Remove, which follows no link at a last component;
// on Windows it is tried again as Remove's doc says, and in the walk while emptying holds, as
// retried says. Each try's denial is looked into, so a part going (deniedGone) ends the tries there,
// as errGoing. A refusal is an *fs.PathError naming at, and with goneOK a part gone or going is
// nil, as removed.
func removeName(dir *os.Root, part, at string, reached func(step string), goneOK bool, emptying func() bool) error {
	err := retried(func() error {
		err := dir.Remove(part)
		if err != nil {
			reached(stepTried)
		}
		if deniedGone(dir, part, err) {
			return errGoing
		}
		return err
	}, emptying)
	if err == nil || goneOK && errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if pe, ok := errors.AsType[*fs.PathError](err); ok {
		err = pe.Err
	}
	return &fs.PathError{Op: opRemove, Path: at, Err: heldPast(err)}
}

// removeTree removes part in dir, and first, when it is a folder and not a link, everything in it.
// A part gone at its look, at its remove, or as emptied finds it, is removed.
func removeTree(dir *os.Root, part, at string, reached func(step string), owner int) error {
	look, err := dir.Lstat(part)
	if err != nil {
		reached(stepRefused)
	}
	if goneAt(dir, part, err) {
		return nil
	}
	if err != nil {
		return err
	}
	if look.IsDir() && linkKind(look.Mode()) == "" {
		reached(stepLooked)
		if gone, err := emptied(dir, part, look, at, reached, owner); gone || err != nil {
			return err
		}
	}
	reached(stepRemoving)
	return removeName(dir, part, at, reached, true, func() bool {
		if !look.IsDir() || !nothingLive(dir, part, look, at) {
			return false
		}
		reached(stepWaiting)
		return true
	})
}

// emptied removes everything in the folder part in dir, given its owner's write bit first as
// ownerBits gives it, opened by next, which refuses it unless it is the folder look found, and closes it
// before the folder itself is removed. Where one of these finds it changed or gone, gone is whether
// part is gone, as lookedAgain says.
func emptied(dir *os.Root, part string, look fs.FileInfo, at string, reached func(step string), owner int) (gone bool, err error) {
	if err := ownerBits(dir, part, look, at, owner); err != nil {
		return lookedAgain(dir, part, err)
	}
	sub, err := next(dir, part, look, at)
	if err != nil {
		return lookedAgain(dir, part, err)
	}
	defer closing(sub, &err)
	f, err := sub.Open(".")
	if err != nil {
		return lookedAgain(dir, part, err)
	}
	reached(stepOpened)
	names, err := f.Readdirnames(-1)
	if errors.Is(err, fs.ErrNotExist) { // removed since its open, by another: dead, so no names, and its own remove says gone
		names, err = nil, nil
	}
	if err = errors.Join(err, f.Close()); err != nil {
		return lookedAgain(dir, part, err)
	}
	for _, n := range names {
		if err := removeTree(sub, n, at+"/"+n, reached, owner); err != nil {
			return false, err
		}
	}
	return false, nil
}

// lookedAgain looks at part in dir once more, after err, which found the folder there changed
// (ErrOutside) or gone: nothing there now is that folder removed, by another process, and gone.
// Anything there, another file or folder than the one looked at, keeps err, as does any other err.
func lookedAgain(dir *os.Root, part string, err error) (gone bool, _ error) {
	if !errors.Is(err, ErrOutside) && !goneAt(dir, part, err) {
		return false, err
	}
	if _, again := dir.Lstat(part); goneAt(dir, part, again) {
		return true, nil
	}
	return false, err
}

// goneAt is whether err, from a look at part in dir or its open, says nothing is there: not there,
// or on Windows a denial of a name going, as deniedGone tells it from every other denial.
func goneAt(dir *os.Root, part string, err error) bool {
	return errors.Is(err, fs.ErrNotExist) || deniedGone(dir, part, err)
}

// ownerBits gives the folder part in dir, which look found, its owner's write bit when owner owns
// it and it lacks the bit, keeping every other bit: by fchmod on the folder opened from dir and held
// to be the one look found, or refused as next refuses one, before next opens it as a root. Owner
// noOwner, a folder of another owner's, one without its owner's search bit, which next refuses,
// and one whose stat holds no owner, as Windows' does, are left as they are, and nothing is opened.
func ownerBits(dir *os.Root, part string, look fs.FileInfo, at string, owner int) error {
	if uid, ok := uidOf(look); !ok || uid != owner || look.Mode()&0o300 != 0o100 {
		return nil
	}
	f, err := dir.OpenFile(part, os.O_RDONLY|noWait|folderOnly, 0)
	if swappedAt(dir, err) {
		return changedAt(at)
	}
	if err != nil {
		return err
	}
	held, err := f.Stat()
	if err == nil && !os.SameFile(look, held) {
		err = changedAt(at)
	}
	if err == nil {
		if uid, ok := uidOf(held); ok && uid == owner && held.Mode()&0o100 != 0 {
			err = f.Chmod(held.Mode()&(fs.ModePerm|fs.ModeSetuid|fs.ModeSetgid|fs.ModeSticky) | 0o200)
		}
	}
	return errors.Join(err, f.Close())
}
