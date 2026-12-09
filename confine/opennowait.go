package confine

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// OpenNoWait opens name in root as root.OpenFile does, by os.Root's rule for links: a link at any
// component that stays inside the root is followed, and one that leads outside it, a chain that
// ends outside among them, is refused with an *fs.PathError matching ErrOutside. Open follows no
// link at all; OpenNoWait is for a name the program's own tree may hold as a link to a file
// beside it, as .env to .env.local, where Open, which refuses that link, is for a name an
// untrusted hand may have planted a link at. Like os.Root, and unlike Open, it opens a file with
// a second name, a hard link, to be written, and takes a name os.Root takes. A name with a
// file's fork in it (..namedfork, in any case) is refused, as by every call of confine. Any other
// error is an *fs.PathError of op open naming name, holding the system's error, so a missing name
// matches fs.ErrNotExist, and a root already closed fs.ErrClosed and not ErrOutside.
//
// The open never waits: on Unix it is made with O_NONBLOCK, as Open's is, so a pipe at the name,
// or at the end of an in-root link, opens at once to be read, or is refused at once (ENXIO) to be
// written with no reader. A regular file or a folder reads and writes as it would without. That
// speaks of the open alone: on some systems, macOS among them, the file keeps O_NONBLOCK, so a Read
// of a pipe it opened, while a writer holds the pipe and has written nothing yet, may return at
// once with EAGAIN where Linux waits for bytes.
// Elsewhere it is the plain open, as an open of a name there never waits for a pipe's other end.
// On Windows a root on a host's pipes is refused first, as by Open.
func OpenNoWait(root *os.Root, name string, flag int, perm fs.FileMode) (*os.File, error) {
	if forked(filepath.ToSlash(name), "/") {
		return nil, &fs.PathError{Op: opOpen, Path: filepath.ToSlash(name), Err: fmt.Errorf("it names a file's fork, %s, not a name in a folder: %w", namedFork, ErrOutside)}
	}
	if err := rootOnPipes(root, name); err != nil {
		return nil, err
	}
	f, err := root.OpenFile(name, flag|noWait, perm)
	if escapes(root, err) {
		return nil, &fs.PathError{Op: opOpen, Path: filepath.ToSlash(name), Err: fmt.Errorf("it leads outside the folder, by its name or a link: %w", ErrOutside)}
	}
	if err != nil {
		if pe, ok := errors.AsType[*fs.PathError](err); ok {
			err = pe.Err
		}
		return nil, &fs.PathError{Op: opOpen, Path: filepath.ToSlash(name), Err: err}
	}
	return f, nil
}
