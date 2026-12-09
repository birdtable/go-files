// Package nowait opens a file by its path as os.OpenFile does, and never waits for a pipe's other
// end. That is all it adds, with Read, which reads a regular file by its path through that open,
// capped. It follows a link at any component, the last included, as os.OpenFile does, and holds the
// path beneath no folder. Open checks nothing of what it opened; Read takes a regular file alone,
// by the handle's Stat. A program that must follow no link opens and reads through confine instead.
// On Windows a link at the path to another host's share, \\host\share\..., is followed too, and the
// open connects to that host and authenticates the caller to it, so a program that does not own the
// folder judges the path with trust first.
//
// Built on os.OpenFile, with O_NONBLOCK on Unix, and O_NOCTTY besides for Read; Read on Windows
// opens by internal/winapi's OpenFolder, a CreateFile that asks for identification alone. The
// program configures the path, Open's flags and mode, and Read's cap. It imports the standard
// library alone, and on Windows internal/winapi.
package nowait

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// Open opens name, a clean absolute path, as os.OpenFile does, and never waits: on Unix it is
// made with O_NONBLOCK, so a pipe at name opens at once to be read, or is refused at once (ENXIO)
// to be written with no reader. A regular file or a folder reads and writes as without. It follows
// a link at any component, as os.OpenFile does, and checks nothing of what it opened, so the
// caller checks what it got. A name that is not absolute and clean is refused, matching
// fs.ErrInvalid, and nothing is opened. On Windows it asks for no quality of service, as os.OpenFile
// asks none, so a name that is a pipe, or a link or a junction to one, gives the pipe's server the
// caller's token at impersonation, to act as the caller with every right its account holds: a caller
// handed a name another account chose judges it with trust first.
func Open(name string, flag int, perm fs.FileMode) (*os.File, error) {
	if err := clean(name); err != nil {
		return nil, err
	}
	return os.OpenFile(name, flag|noWait, perm) //nolint:gosec // G304: the caller names the path, which is what Open is for
}

// clean refuses name, as Open and Read refuse it, where it is not a clean absolute path.
func clean(name string) error {
	if !filepath.IsAbs(name) || filepath.Clean(name) != name {
		return &fs.PathError{Op: "open", Path: name, Err: fmt.Errorf("it is not a clean absolute path: %w", fs.ErrInvalid)}
	}
	return nil
}
