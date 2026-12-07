package confine

import (
	"errors"
	"io/fs"
	"os"

	"golang.org/x/sys/unix"
)

// listAttrs is the attributes Linux keeps a folder's access lists in: its POSIX access list, the
// default list what is made in it inherits, an NFSv4 mount's list and a CIFS mount's list.
func listAttrs() [4]string {
	return [...]string{"system.posix_acl_access", "system.posix_acl_default", "system.nfs4_acl", "system.cifs_acl"}
}

// listed is the first of listAttrs that the folder f at at holds, read on its descriptor with
// fgetxattr, never by a name, or "" where it holds none (firstListed).
func listed(f *os.File, at string) (string, error) {
	c, err := f.SyscallConn()
	if err != nil {
		return "", err
	}
	return firstListed(at, func(name string) error {
		var gerr error
		if cerr := c.Control(func(fd uintptr) { _, gerr = unix.Fgetxattr(int(fd), name, nil) }); cerr != nil {
			return cerr
		}
		return gerr
	})
}

// firstListed is the first of listAttrs that get, a read of the attribute it is given, answers nil
// for, or "" where it answers each that it is not there. No attribute, or a file system that keeps
// none of that kind, is not there; any other error is an error, so the folder is not judged.
func firstListed(at string, get func(name string) error) (string, error) {
	for _, name := range listAttrs() {
		err := get(name)
		switch {
		case err == nil:
			return name, nil
		case errors.Is(err, unix.ENODATA), errors.Is(err, unix.ENOTSUP):
			continue
		}
		return "", &fs.PathError{Op: "fgetxattr", Path: at, Err: err}
	}
	return "", nil
}
