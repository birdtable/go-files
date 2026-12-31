package confine

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// RenameNoReplace moves from to to, both in root, and refuses with fs.ErrExist when to is there,
// so nothing is ever replaced. It refuses, with an error matching ErrOutside, a link or junction
// at any component of either name, the last included, a name that is not clean and local or is
// the root, and a file with a second name, a hard link: a hard link to a file elsewhere in the
// root is that file, and no walk sees it. On Windows it refuses, in the same way and before any
// call, a name with a component that ends in a dot or a space.
//
// On Linux it is renameat2 with RENAME_NOREPLACE, and on macOS renameatx_np with RENAME_EXCL,
// from folders opened with no link followed; a kernel or file system that does not take the flag
// refuses with an error matching errors.ErrUnsupported. On Windows it moves by handle, from folders
// it holds open so none can be swapped for a junction. The call refuses a name taken since the look,
// but for another name of the moved entry itself: a second name of it, be it a file or a link, or its
// own name in another case. There the answer may be nil: on Windows, in any folder, with the entry at
// to; on macOS, in one folder that ignores case, with it perhaps still at from. It keeps a name, and no
// other is replaced. FreeBSD and the others refuse with errors.ErrUnsupported. A refusal moves nothing.
func RenameNoReplace(root *os.Root, from, to string) error {
	return renameIn(root, from, to, actMove)
}

// RenameEntry moves the entry at from, whatever it is, to to, as RenameNoReplace moves a file: a
// link, a junction, a link to nothing and a file with a second name are moved as they are. Nothing
// is followed or opened through the entry, and what it leads to is not touched. A name at to,
// whatever it is, is fs.ErrExist, a link and a hard link among them, with RenameNoReplace's one
// exception. All else is RenameNoReplace's: a link or junction on the way to either name is refused,
// and so is a name it refuses, with an error matching ErrOutside, and a system or file system with no
// such move refuses with one matching errors.ErrUnsupported. A refusal moves nothing.
//
// The caller gives up what RenameNoReplace's refusals hold: the entry moved may be a second name of
// a file elsewhere, and a relative link moved to another folder leads somewhere else from there.
//
// Where the folder ignores case, the look at to answers fs.ErrExist to a change of case alone, a to
// A, on every system; an entry put at from after that look may go through, by the same exception.
// Where it does not, A is another name, and the entry is moved.
//
// On Linux and macOS the entry is looked at and not held, so one put at from between the look and
// the move is moved in its place, whatever it is: a caller to whom that matters looks at it once it is
// moved. On Windows the entry is held from the look at it to the move; to is looked at before that.
func RenameEntry(root *os.Root, from, to string) error {
	return renameIn(root, from, to, actEntry)
}

// RenameExchange swaps a and b in root, both of which must be there, under RenameNoReplace's
// refusals. On Linux it is renameat2 with RENAME_EXCHANGE, and on macOS renameatx_np with
// RENAME_SWAP. Where the system or the file system has no such swap, Windows and FreeBSD among
// them, it refuses with ErrNoExchange, which matches errors.ErrUnsupported, and nothing moves.
func RenameExchange(root *os.Root, a, b string) error {
	return renameIn(root, a, b, actSwap)
}

// act is which of the three calls a rename is.
type act int

const (
	actMove  act = iota // RenameNoReplace
	actEntry            // RenameEntry: neither last component is refused for what it is
	actSwap             // RenameExchange
)

func renameIn(root *os.Root, from, to string, how act) error {
	for _, name := range []string{from, to} {
		if err := refusedName(opRename, name); err != nil {
			return err
		}
	}
	if err := rootOnPipes(root, from); err != nil {
		return err
	}
	if how == actSwap && !swaps {
		return &fs.PathError{Op: opRename, Path: filepath.ToSlash(from), Err: fmt.Errorf("this system has no such call: %w", ErrNoExchange)}
	}
	return rename(root, from, to, how)
}

// refusedName refuses name, matching ErrOutside, as an act of op on it refuses it: one that is not
// clean and local, the root itself, and on Windows one with a component that ends in a dot or a
// space.
func refusedName(op, name string) error {
	if err := clean(name); err != nil || name == "." {
		return &fs.PathError{Op: op, Path: filepath.ToSlash(name), Err: unclean(name, "it is not a clean name below the root")}
	}
	if stripsTrail && trailed(name, string(filepath.Separator)) {
		return &fs.PathError{Op: op, Path: filepath.ToSlash(name), Err: fmt.Errorf("a component of it ends in a dot or a space, which the Win32 name rules strip, so it would name one file to os.Root and another to the call: %w", ErrOutside)}
	}
	return nil
}

// trailed is whether a component of name ends in a dot or a space: os.Root's Win32 opens strip
// both, the NT calls of the Windows move do not, and filepath.IsLocal takes such a name.
func trailed(name, sep string) bool {
	return slices.ContainsFunc(strings.Split(name, sep), func(p string) bool { return strings.HasSuffix(p, ".") || strings.HasSuffix(p, " ") })
}
