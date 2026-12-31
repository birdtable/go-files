package confine

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows" //nolint:depguard // arch.ports.24: confine is the platform library that holds each system's calls; the target is opened by CreateFile

	"github.com/birdtable/go-files/internal/winapi"
)

// secondName makes at a second name of the file at target, on the file's own handle: the one looked
// at is the one linked, whatever is at target by then. at's folders are held as linkWith holds them.
func secondName(root *os.Root, target, at string, step func(string)) (err error) {
	f, err := holdTarget(target)
	if err != nil {
		return notLinked(target, at, err)
	}
	defer closeHeld(f)
	step(stepTarget)
	top, err := root.Open(".")
	if err != nil {
		return fmt.Errorf("open the root: %w", err)
	}
	defer closeHeld(top)
	dirs, err := hold(windows.Handle(top.Fd()), at, opWalk)
	if err != nil {
		return err
	}
	defer closing(dirs, &err)
	step(stepName)
	err = winapi.Link(windows.Handle(f.Fd()), dirs.in, filepath.Base(at))
	switch {
	case errors.Is(err, fs.ErrExist):
		return madeErr(at, err)
	case err != nil:
		return notLinked(target, at, err)
	}
	return nil
}

// holdTarget opens target, following no reparse point at its last name, for its attributes, which a
// hard link's make takes the right to write, and refuses what is not a regular file by that handle.
// The look before it asks for no right to write, so a pipe or a device there is opened with none.
func holdTarget(target string) (*os.File, error) {
	switch {
	case trailed(target, string(filepath.Separator)):
		return nil, fmt.Errorf("a component of the target ends in a dot or a space, which the Win32 name rules strip, so it names another file than it says: %w", fs.ErrInvalid)
	case strings.Contains(target[len(filepath.VolumeName(target)):], ":"):
		return nil, fmt.Errorf("the target names a file's stream, not a file: %w", fs.ErrInvalid)
	}
	info, err := sysLstat(target)
	if err != nil {
		return nil, fmt.Errorf("look at the target: %w", err)
	}
	if err := plainTarget(info); err != nil {
		return nil, err
	}
	name, err := windows.UTF16PtrFromString(target)
	if err != nil {
		return nil, fmt.Errorf("the target holds a NUL: %w", fs.ErrInvalid)
	}
	h, err := winapi.CreateFile(name, windows.FILE_READ_ATTRIBUTES|windows.FILE_WRITE_ATTRIBUTES,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, windows.OPEN_EXISTING,
		windows.FILE_FLAG_BACKUP_SEMANTICS|windows.FILE_FLAG_OPEN_REPARSE_POINT)
	if err != nil {
		return nil, fmt.Errorf("open the target: %w", err)
	}
	f := os.NewFile(uintptr(h), target)
	info, err = f.Stat()
	if err != nil {
		err = fmt.Errorf("look at the target: %w", err)
	} else {
		err = plainTarget(info)
	}
	if err != nil {
		closeHeld(f)
		return nil, err
	}
	return f, nil
}
