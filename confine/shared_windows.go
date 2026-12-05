//go:build windows

package confine

import (
	"errors"
	"fmt"
	"io/fs"
	"os"

	"golang.org/x/sys/windows"

	"github.com/birdtable/go-files/internal/winapi"
)

// linkCount is the count of names the volume reports for the file f is a handle to, its
// NumberOfLinks, read from the handle: Windows' stat does not carry it.
func linkCount(f *os.File, _ fs.FileInfo) (int, error) {
	var d windows.ByHandleFileInformation
	if err := windows.GetFileInformationByHandle(windows.Handle(f.Fd()), &d); err != nil {
		return 0, err
	}
	return countOf(uint64(d.NumberOfLinks)), nil
}

// noWait is nothing: an open of a name never waits for a pipe's other end here.
const noWait = 0

// folderOnly is nothing: the check of the opened handle refuses anything that is not a folder.
const folderOnly = 0

func openedNotFolder(error) bool { return false }

// uidOf is nothing: a folder here has a SID, and only the empty half of fresh holds it.
func uidOf(fs.FileInfo) (int, bool) { return -1, false }

// folderMode is nothing: a new folder has the owner-only list it was made with (newFolderHeld).
func folderMode(*os.File, fs.FileInfo, fs.FileMode) error { return nil }

// inheritsElsewhere is inherits with this account taken as another in the owner check, a test's
// alone and read only under testing.Testing() (winapi.Inherited), as no plain token can make a folder
// another account owns. It is past every kind of mkdir.go's, so no maker's walk takes it.
const inheritsElsewhere = grouped + 1

// listedAs holds f, the folder at at that this call made, to the list newFolderHeld made it with,
// read from f, the make's own handle, so the list read is the folder this call made. Mkdir's
// (ownerOnly) is this account's, protected, granting SYSTEM and this account alone
// (winapi.Private): one given any other owner or list since is refused with ErrOutside, and
// nothing is done to it or removed. MkdirShared's (inherits) has no list of its own, so it is held
// to that: this account's, or Administrators' where this token is elevated, with a list that is
// not protected and whose every entry is inherited (winapi.Inherited), the one the system gave it
// from the folder above; one given another owner, an entry of its own or a protected list since is
// refused with ErrOutside the same way. MkdirGroup's (grouped) is Mkdir's and the group's one
// entry, exactly (groupHeld), and any other is refused with ErrOutside the same way.
func listedAs(f *os.File, at string, w walk) error {
	k := w.kind
	if k == grouped {
		ok, err := groupHeld(f, nil, w.group, w.perm)
		if err == nil && !ok {
			err = &fs.PathError{Op: opWalk, Path: at, Err: fmt.Errorf("the folder this call made has another owner or access list now than the owner-only one and the group %q's entry: it was swapped, and nothing was done to it: %w", w.group.name, ErrOutside)}
		}
		return err
	}
	if k == ownerOnly {
		ok, err := winapi.Private(windows.Handle(f.Fd()))
		if err == nil && !ok {
			err = &fs.PathError{Op: opWalk, Path: at, Err: fmt.Errorf("the folder this call made has another owner or access list now: it was swapped, and nothing was done to it: %w", ErrOutside)}
		}
		return err
	}
	ok, err := winapi.Inherited(windows.Handle(f.Fd()), k == inheritsElsewhere)
	if err == nil && !ok {
		err = &fs.PathError{Op: opWalk, Path: at, Err: fmt.Errorf("the folder this call made has another owner or an access list of its own now: it was swapped, and nothing was done to it: %w", ErrOutside)}
	}
	return err
}

// heldPerm refuses, with ErrNoMode, a perm the owner-only access list would give more than: one
// without owner read, write and search (0o700), or with any bit beyond the nine permission bits,
// as setuid, setgid and sticky are. Group and other bits are taken, and the list is narrower than
// they ask. A perm Mkdir refuses on every system with fs.ErrInvalid, bits beyond the nine or no
// owner read and search, matches it too, as it does on Unix.
func heldPerm(perm fs.FileMode) error {
	switch {
	case perm&^fs.ModePerm != 0 || perm&ownerReadSearch != ownerReadSearch:
		return fmt.Errorf("the mode %v: %w: %w", perm, ErrNoMode, fs.ErrInvalid)
	case perm&0o700 != 0o700:
		return fmt.Errorf("the mode %v: %w", perm, ErrNoMode)
	}
	return nil
}

// newFolderHeld makes part in cur with the owner-only access list (winapi.MakeFolderHeld), which
// what is made in it inherits; or, for MkdirShared, with no list of its own, inheriting the folder
// above's (winapi.MakeFolderShared); or, for MkdirGroup, with the owner-only list and the group's
// entry (winapi.MakeFolderGrouped). Each way it answers the make's own handle, which shares no
// delete, so the folder cannot leave the name while intoKept judges it. A volume that keeps no
// access lists is refused with ErrNoAccessList either way; w's listless takes every volume as one
// (mkdir).
func newFolderHeld(cur *os.Root, part string, w walk) (*os.File, error) {
	refuse := winapi.Listless{Err: ErrNoAccessList, Test: w.listless}
	if w.kind == grouped {
		return winapi.MakeFolderGrouped(cur.Open, part, refuse, w.group.sid, groupRights(w.perm))
	}
	if w.kind != ownerOnly {
		return winapi.MakeFolderShared(cur.Open, part, refuse)
	}
	return winapi.MakeFolderHeld(cur.Open, part, refuse)
}

// flushRoot is nothing: Windows cannot open a folder to flush it.
func flushRoot(*os.Root) error { return nil }

// waitLast is the last wait of retried's window while emptying holds, winapi.AgainLast.
const waitLast = winapi.AgainLast

// retried is op, tried again for about 635 ms while another process holds the file (winapi.Retried),
// and for about 10.2 s (winapi.AgainLast) while it is a folder's removal refused as not empty and
// emptying holds: a folder whose names left are all delete-pending is not empty to Windows until
// each one's last handle closes.
func retried(op func() error, emptying func() bool) error {
	return winapi.RetriedOn(op, func(err error) bool {
		return (errors.Is(err, windows.ERROR_DIR_NOT_EMPTY) || errors.Is(err, windows.STATUS_DIRECTORY_NOT_EMPTY)) && emptying()
	})
}

// nothingLive is whether the folder part in dir holds no name but ones going (going), so that a
// removal refused as not empty may pass once their handles close: opened by next, which refuses
// it unless it is the folder look found, it lists no names, or only names delete-pending or gone.
// A folder gone, or going itself, by a look again at part (goneAt), is too: its removal tried
// again answers it gone. One that holds any other name, another folder at part, or a folder that
// cannot be read, is not.
func nothingLive(dir *os.Root, part string, look fs.FileInfo, at string) bool {
	sub, err := next(dir, part, look, at)
	if err != nil {
		_, err = dir.Lstat(part)
		return goneAt(dir, part, err)
	}
	defer sub.Close() //nolint:errcheck // read only; nothing is written through it
	d, err := sub.Open(".")
	if err != nil {
		return false
	}
	defer d.Close() //nolint:errcheck // read only; nothing is written through it
	names, err := d.Readdirnames(-1)
	if err != nil {
		return false
	}
	for _, n := range names {
		if !going(d, n) {
			return false
		}
	}
	return true
}

// heldPast is err, a removal refused past the window, made to match fs.ErrPermission where it is a
// sharing violation, as a denial already does.
func heldPast(err error) error {
	if errors.Is(err, windows.ERROR_SHARING_VIOLATION) && !errors.Is(err, fs.ErrPermission) {
		return fmt.Errorf("%w, and it was held open past the window: %w", err, fs.ErrPermission)
	}
	return err
}

// deniedGone is whether err, a denial at part in dir, is part's going (going): delete-pending,
// removed by another process that still holds it open, its name kept until that handle closes, or
// gone since. A delete-pending name answers the one Win32 denial every other refusal of access
// does. A dir that cannot be opened again leaves err the refusal it is.
func deniedGone(dir *os.Root, part string, err error) bool {
	if !errors.Is(err, windows.ERROR_ACCESS_DENIED) {
		return false
	}
	d, err := dir.Open(".")
	if err != nil {
		return false
	}
	defer d.Close() //nolint:errcheck // read only; nothing is written through it
	return going(d, part)
}

// going is whether name in the folder open at d is delete-pending or gone: opened by d's handle,
// following no reparse point, for its attributes alone and sharing all, only the open's
// STATUS_DELETE_PENDING or STATUS_OBJECT_NAME_NOT_FOUND is that. An open that passes, or is refused
// any other way, is not.
func going(d *os.File, name string) bool {
	h, err := winapi.OpenAt(windows.Handle(d.Fd()), name, winapi.How{Access: windows.FILE_READ_ATTRIBUTES,
		Share: windows.FILE_SHARE_READ | windows.FILE_SHARE_WRITE | windows.FILE_SHARE_DELETE, Disposition: windows.FILE_OPEN, Attributes: windows.OBJ_CASE_INSENSITIVE})
	if err == nil {
		windows.CloseHandle(h) //nolint:errcheck,gosec // opened for its status alone
		return false
	}
	return errors.Is(err, windows.STATUS_DELETE_PENDING) || errors.Is(err, windows.STATUS_OBJECT_NAME_NOT_FOUND)
}
