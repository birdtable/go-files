package confine

import (
	"errors"
	"io/fs"
	"os"

	"golang.org/x/sys/unix"
)

// posixLists are the attributes Linux keeps a folder's POSIX lists in: its access list, and the
// default list what is made in it inherits.
var posixLists = [...]string{"system.posix_acl_access", "system.posix_acl_default"}

// posixListed is the first of posixLists the folder f at at holds, read on its descriptor with
// fgetxattr, never by a name, or "" where it holds neither. No attribute, or a file system with no
// lists, is none; any other error is an error, so the folder is not judged.
func posixListed(f *os.File, at string) (string, error) {
	c, err := f.SyscallConn()
	if err != nil {
		return "", err
	}
	for _, name := range posixLists {
		var gerr error
		if cerr := c.Control(func(fd uintptr) { _, gerr = unix.Fgetxattr(int(fd), name, nil) }); cerr != nil {
			return "", cerr
		}
		switch {
		case gerr == nil:
			return name, nil
		case errors.Is(gerr, unix.ENODATA), errors.Is(gerr, unix.ENOTSUP):
			continue
		}
		return "", &fs.PathError{Op: "fgetxattr", Path: at, Err: gerr}
	}
	return "", nil
}
