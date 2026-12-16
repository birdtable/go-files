// Package clone makes a copy-on-write clone of a folder: clonefile(2) on darwin, FICLONE per file on
// Linux. Where the file system or the pair of volumes cannot clone, it says so with ErrNoClone, and
// the caller makes its copy its own way: Tree never copies in full.
//
// On both systems the caller owns the clone; permission bits, the sticky bit and a file's access
// and modification times are kept; setuid and setgid bits are turned off; a folder's times are the
// clone's own; and no ACL of src's is copied. Two things differ: darwin's clonefile keeps extended
// attributes, and Linux's walk does not; and darwin clones a FIFO or a socket in src, where Linux's
// walk refuses one.
package clone

import (
	"context"
	"errors"
	"fmt"
)

// ErrNoClone is a clone the file system cannot make: one that cannot clone, a pair of volumes, or a
// system with no clone at all. The error wraps it and the cause together, EXDEV, ENOTSUP or
// EOPNOTSUPP, or errors.ErrUnsupported on a system with no clone, so errors.Is finds either.
var ErrNoClone = errors.New("clone: the file system cannot clone this")

// Tree clones the folder src to dst, which must not exist, in a parent that must: Tree makes no
// parents. src must be a folder itself, not a symlink to one.
//
// A dst inside src, a src inside dst, or the two as one folder, once each path's links are
// followed, is refused with an error naming both, before anything is made. An existing dst gives an
// error matching fs.ErrExist, and dst is left as it is: a src inside dst, or one with it, among
// them. On any other failure, ctx's among them, Tree removes what it made and nothing else. On darwin that is nothing:
// clonefile makes the clone or nothing, one another process makes between Tree's look and
// clonefile's own exclusive create is refused by clonefile, and what is at dst's name after a
// failed clonefile is left as it is. On Linux dst is made by an exclusive Mkdir in a root held on
// its parent, then opened as a root of its own and held to be the folder made: still a folder at
// its name, not a link, this account's and empty. One that is not, a link another account swapped
// in among them, is refused, and nothing is cloned into it, chmodded or removed. A mount that
// reports another owner for what this account makes, such as NFS with root squashed, has its dst
// refused the same way, with a plain error, not ErrNoClone, and that empty dst left. One swap passes,
// as confine.Mkdir's does on Unix: an empty folder of this account's renamed in at dst's name. On a
// failure after that, Tree empties dst through its root and removes it only while it is still that
// folder, so it removes only its own. src is held the same way, and each file is opened without
// blocking and held to be the regular file looked at.
//
// On Linux the walk goes through os.Root at both ends, so no symlink is followed: one is made again
// with the same target, even a target outside src. Each folder of src is walked through a root of
// its own, held to be the folder looked at, and one swapped since its look is refused; a folder of
// src that is dst itself, as through a bind mount, is refused too. Regular files are cloned with
// FICLONE. Each entry's permission and sticky bits are set as src's, a folder's read through the
// folder opened, its setuid and setgid bits off, a folder's
// after its contents; a file's access and modification times are set as src's, and a folder's are
// left as the walk made them. A symlink's own times are not set. No owner, extended attribute or
// ACL is copied. Hard links come out as separate clones. A FIFO, device or socket is an error
// naming its path. ctx is checked before each entry.
//
// On darwin it is one clonefile call with CLONE_NOFOLLOW and CLONE_NOOWNERCOPY, after one check of
// ctx. clonefile(2) keeps each entry's extended attributes, permission and sticky bits and a file's
// times. It turns setuid and setgid bits off, a folder's as well as a file's, which its man page
// does not say, and gives each folder the time of the clone. dst takes the ACLs its parent passes
// down, and no entry takes src's. A FIFO or a socket in src is cloned as one.
//
// On every other system Tree returns ErrNoClone, wrapping errors.ErrUnsupported, once ctx is
// checked: it looks at neither path, opens nothing and makes no dst.
func Tree(ctx context.Context, src, dst string) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("clone: %w", err)
	}
	return tree(ctx, src, dst)
}
