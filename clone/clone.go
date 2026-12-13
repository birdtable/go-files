// Package clone makes a copy-on-write clone of a folder: clonefile(2) on darwin, FICLONE per file on
// Linux. Where the file system or the pair of volumes cannot clone, it says so with ErrNoClone, and
// the caller makes its copy its own way: Tree never copies in full.
//
// On both systems the caller owns the clone; permission bits, the sticky bit and a file's access
// and modification times are kept; setuid and setgid bits are turned off; a folder's times are the
// clone's own; and no ACL of src's is copied. One thing differs: darwin's clonefile keeps extended attributes, and Linux's walk does not.
package clone

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// ErrNoClone is a clone the file system cannot make: one that cannot clone, a pair of volumes, or a
// system with no clone at all. The error wraps it and the cause together, EXDEV, ENOTSUP or
// EOPNOTSUPP, or errors.ErrUnsupported on a system with no clone, so errors.Is finds either.
var ErrNoClone = errors.New("clone: the file system cannot clone this")

// Tree clones the folder src to dst, which must not exist, in a parent that must: Tree makes no
// parents. src must be a folder itself, not a symlink to one.
//
// An existing dst gives an error matching fs.ErrExist, and dst is left as it is. On any other
// failure, ctx's among them, Tree removes what it made and nothing else. On darwin that is a dst
// that was not there before the call: one another process makes between Tree's look and clonefile's
// own exclusive create is refused by clonefile, but one made after a failed clonefile and before
// Tree's removal is removed with it. On Linux dst is made by an exclusive Mkdir, so Tree removes
// only its own.
//
// On Linux the walk goes through os.Root at both ends, so no symlink is followed: one is made again
// with the same target, even a target outside src. Regular files are cloned with FICLONE. Each
// entry's permission and sticky bits are set as src's, its setuid and setgid bits off, a folder's
// after its contents; a file's access and modification times are set as src's, and a folder's are
// left as the walk made them. A symlink's own times are not set. No owner, extended attribute or
// ACL is copied. Hard links come out as separate clones. A FIFO, device or socket is an error
// naming its path. ctx is checked before each entry.
//
// On darwin it is one clonefile call with CLONE_NOFOLLOW and CLONE_NOOWNERCOPY, after one check of
// ctx. clonefile(2) keeps each entry's extended attributes, permission and sticky bits and a file's
// times. It turns setuid and setgid bits off, a folder's as well as a file's, which its man page
// does not say, and gives each folder the time of the clone. dst takes the ACLs its parent passes
// down, and no entry takes src's.
//
// On every other system Tree returns ErrNoClone, wrapping errors.ErrUnsupported, and makes no dst.
func Tree(ctx context.Context, src, dst string) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("clone: %w", err)
	}
	info, err := os.Lstat(src)
	if err != nil {
		return fmt.Errorf("clone: %w", err)
	}
	if !info.IsDir() {
		return fmt.Errorf("clone: %s is a %s, not a folder", src, kind(info.Mode()))
	}
	if _, err := os.Lstat(dst); err == nil {
		return fmt.Errorf("clone: %s: %w", dst, fs.ErrExist)
	} else if !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("clone: %w", err)
	}
	parent := filepath.Dir(dst)
	if pinfo, err := os.Stat(parent); err != nil {
		return fmt.Errorf("clone: dst's parent: %w", err)
	} else if !pinfo.IsDir() {
		return fmt.Errorf("clone: dst's parent %s is not a folder", parent)
	}
	return tree(ctx, src, dst)
}

// kind names what a mode is, for an error.
func kind(m fs.FileMode) string {
	switch {
	case m&fs.ModeSymlink != 0:
		return "symlink"
	case m.IsRegular():
		return "file"
	case m&fs.ModeNamedPipe != 0:
		return "FIFO"
	case m&fs.ModeSocket != 0:
		return "socket"
	case m&fs.ModeDevice != 0:
		return "device"
	default:
		return "file of mode " + m.String()
	}
}
