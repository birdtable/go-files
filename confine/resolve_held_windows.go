package confine

import (
	"fmt"
	"io/fs"
	"os"
	"strings"

	"golang.org/x/sys/windows"

	"github.com/birdtable/go-files/internal/winapi"
)

// openHeldTop opens top, the top of a volume, a share or a mount point's volume, by its name,
// with no pipe's server let act as the caller, after the walk's refusals of a device and of a host's
// pipes share. A host alone, \\host\, is not opened: nil.
func openHeldTop(top string) (*os.File, error) {
	if hostAlone(top) {
		return nil, nil
	}
	if err := notDevice(opResolve, top); err != nil {
		return nil, err
	}
	if err := onShare(top); err != nil {
		return nil, err
	}
	return winapi.OpenPath(top, false)
}

// hostAlone is whether top is a host with no share, \\host\.
func hostAlone(top string) bool {
	if len(top) < 3 || !os.IsPathSeparator(top[0]) || !os.IsPathSeparator(top[1]) || devicePath(top) {
		return false
	}
	return !strings.ContainsAny(strings.TrimRight(top[2:], `\/`), `\/`)
}

// lookHeld opens name in dir, as next, for its attributes alone, sharing all, the name itself
// where it is a reparse point, and answers its Stat with the handle, which the walk reads a link
// from or goes into. Below a host alone, where dir is nil, the share is opened by its name as
// winapi.Lstat opens it. A name that ends in a dot or a space is refused, matching ErrOutside: a
// look by the Win32 rules strips it, and one from the folder's handle does not.
func lookHeld(dir *os.File, next, name string) (fs.FileInfo, *os.File, error) {
	if strings.HasSuffix(name, ".") || strings.HasSuffix(name, " ") {
		return nil, nil, &fs.PathError{Op: opResolve, Path: next, Err: fmt.Errorf("its name ends in a dot or a space, which a look by the Win32 rules strips and a look from its folder's handle keeps: %w", ErrOutside)}
	}
	var f *os.File
	if dir == nil {
		var err error
		if f, err = winapi.OpenPath(next, false); err != nil {
			return nil, nil, err
		}
	} else {
		h, err := winapi.OpenAt(windows.Handle(dir.Fd()), name, winapi.How{Access: windows.FILE_READ_ATTRIBUTES,
			Share: windows.FILE_SHARE_READ | windows.FILE_SHARE_WRITE | windows.FILE_SHARE_DELETE, Disposition: windows.FILE_OPEN, Attributes: windows.OBJ_CASE_INSENSITIVE})
		if err != nil {
			return nil, nil, &fs.PathError{Op: "open", Path: next, Err: winapi.Dos(err)}
		}
		f = os.NewFile(uintptr(h), next)
	}
	fi, err := f.Stat()
	if err != nil {
		closeHeld(f)
		return nil, nil, err
	}
	return fi, f, nil
}

// sameLook is os.SameFile for two of the held walk's looks, which are each a handle's Stat.
func sameLook(a, b fs.FileInfo) bool { return os.SameFile(a, b) }

// readHeld is readLink's answer for next, read from seen, the handle of the walk's look at it.
func readHeld(_, seen *os.File, next, _ string, fi fs.FileInfo) (string, bool, error) {
	target, err := winapi.ReadlinkHandle(windows.Handle(seen.Fd()), next)
	return linkAnswer(next, fi, target, err)
}

// enterHeld is the folder the walk goes into: seen, the folder its look opened, or, at a mount
// point kept as a folder, target, the root of its volume, \\?\Volume{...}\, opened by that name.
func enterHeld(_, seen *os.File, _, _ string, _ fs.FileInfo, target string) (*os.File, error) {
	if target != "" {
		return winapi.OpenPath(target, false)
	}
	return seen, nil
}
