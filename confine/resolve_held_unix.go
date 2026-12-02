//go:build unix

package confine

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"time"

	"golang.org/x/sys/unix"
)

// heldFlags opens a folder the walk holds: a folder alone, no link followed, for search alone where
// the system has a flag for it, so a folder the caller may walk through and not read is opened.
const heldFlags = unix.O_DIRECTORY | unix.O_NOFOLLOW | unix.O_CLOEXEC | searchOnly

// openHeldTop opens top, the root, by its name.
func openHeldTop(top string) (*os.File, error) {
	fd, err := unix.Open(top, heldFlags, 0)
	if err != nil {
		return nil, &fs.PathError{Op: "open", Path: top, Err: err}
	}
	return os.NewFile(uintptr(fd), top), nil
}

// lookHeld is os.Lstat's look at name in dir, as next.
func lookHeld(dir *os.File, next, name string) (fs.FileInfo, *os.File, error) {
	var st unix.Stat_t
	if err := unix.Fstatat(int(dir.Fd()), name, &st, unix.AT_SYMLINK_NOFOLLOW); err != nil {
		return nil, nil, &fs.PathError{Op: "lstat", Path: next, Err: err}
	}
	return statInfo{name, st}, nil, nil
}

// readHeld is readLink's answer for name in dir, read by Readlinkat. A name that is no longer a link,
// or is gone, is refused as changed.
func readHeld(dir, _ *os.File, next, name string, fi fs.FileInfo) (string, bool, error) {
	if fi.Mode()&fs.ModeSymlink == 0 {
		return "", false, nil
	}
	for n := 256; ; n *= 2 {
		buf := make([]byte, n)
		k, err := unix.Readlinkat(int(dir.Fd()), name, buf)
		switch {
		case errors.Is(err, unix.ENOENT) || errors.Is(err, unix.EINVAL):
			return "", false, enteredOther(next)
		case err != nil:
			return "", false, &fs.PathError{Op: "readlink", Path: next, Err: err}
		case k < n:
			return string(buf[:k]), true, nil
		}
	}
}

// enterHeld opens name in dir, a folder alone and no link, and holds it only where it is the file
// the look found, by device and inode.
func enterHeld(dir, _ *os.File, next, name string, fi fs.FileInfo, _ string) (*os.File, error) {
	fd, err := unix.Openat(int(dir.Fd()), name, heldFlags, 0)
	switch {
	case errors.Is(err, unix.ENOENT) || errors.Is(err, unix.ENOTDIR) || errors.Is(err, unix.ELOOP) || errors.Is(err, linkRefused):
		return nil, enteredOther(next)
	case err != nil:
		return nil, &fs.PathError{Op: "open", Path: next, Err: err}
	}
	f := os.NewFile(uintptr(fd), next)
	var st unix.Stat_t
	if err := unix.Fstat(fd, &st); err != nil {
		closeHeld(f)
		return nil, &fs.PathError{Op: "fstat", Path: next, Err: err}
	}
	if was, ok := fi.Sys().(*unix.Stat_t); !ok || st.Dev != was.Dev || st.Ino != was.Ino {
		closeHeld(f)
		return nil, enteredOther(next)
	}
	return f, nil
}

// statInfo is Fstatat's look at name as an fs.FileInfo: its type and permissions as os.Lstat gives
// them, a type it does not know a plain file, its size, no time, and the Stat_t itself as Sys.
type statInfo struct {
	name string
	st   unix.Stat_t
}

func (s statInfo) Name() string       { return s.name }
func (s statInfo) Size() int64        { return s.st.Size }
func (s statInfo) ModTime() time.Time { return time.Time{} }
func (s statInfo) IsDir() bool        { return s.Mode().IsDir() }
func (s statInfo) Sys() any           { return &s.st }

func (s statInfo) Mode() fs.FileMode {
	m := fs.FileMode(s.st.Mode & 0o777)
	switch s.st.Mode & unix.S_IFMT {
	case unix.S_IFDIR:
		m |= fs.ModeDir
	case unix.S_IFLNK:
		m |= fs.ModeSymlink
	case unix.S_IFIFO:
		m |= fs.ModeNamedPipe
	case unix.S_IFSOCK:
		m |= fs.ModeSocket
	case unix.S_IFCHR:
		m |= fs.ModeDevice | fs.ModeCharDevice
	case unix.S_IFBLK:
		m |= fs.ModeDevice
	}
	return m
}

// sameLook is os.SameFile for two of the held walk's looks, which are Fstatat's, statInfo, and which
// os.SameFile never matches: the same device and inode.
func sameLook(a, b fs.FileInfo) bool {
	x, okA := a.(statInfo)
	y, okB := b.(statInfo)
	return okA && okB && x.st.Dev == y.st.Dev && x.st.Ino == y.st.Ino
}

// enteredOther is the refusal of next, a folder the walk looked at and went into, where what it
// went into is not what it looked at, or is gone: it matches ErrChanged.
func enteredOther(next string) error {
	return &fs.PathError{Op: opResolve, Path: next, Err: fmt.Errorf("%w: it was another file, or none, when the walk went into it", ErrChanged)}
}
