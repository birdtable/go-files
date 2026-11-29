package confine

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"syscall"

	"github.com/birdtable/go-files/internal/winapi"
	"golang.org/x/sys/windows"
)

// sysStat is os.Stat by opens that let no pipe's server act as the caller (winapi.Stat).
func sysStat(path string) (fs.FileInfo, error) { return offShare(path, winapi.Stat) }

// sysLstat is os.Lstat by opens that let no pipe's server act as the caller (winapi.Lstat).
func sysLstat(path string) (fs.FileInfo, error) { return offShare(path, winapi.Lstat) }

// offShare is look's answer for path, or, before any open, where path is on a host's pipes share,
// however the walk came to it, an *fs.PathError matching fs.ErrInvalid and ErrOutside.
func offShare(path string, look func(string) (fs.FileInfo, error)) (fs.FileInfo, error) {
	if !pipesShare(path) {
		return look(path)
	}
	return nil, &fs.PathError{Op: "open", Path: path, Err: fmt.Errorf("it is on a host's pipes share, not a path on a drive or a volume, and is not opened: %w", errors.Join(fs.ErrInvalid, ErrOutside))}
}

// openFolderPath opens root, links followed, for its attributes alone, by opens that let no pipe's
// server act as the caller (winapi.OpenPath): a pipe is never waited on, as no open of a name waits
// for one on Windows.
func openFolderPath(root string) (*os.File, error) { return winapi.OpenPath(root, true) }

// throughName is whether err, a look's, may say a name on the path walked through is not a folder:
// Windows answers a path below a file as one below a missing folder, ERROR_PATH_NOT_FOUND, and
// only a missing last name as ERROR_FILE_NOT_FOUND; a link to a file looked at with a trailing
// separator, so followed, answers ERROR_DIRECTORY.
func throughName(err error) bool {
	return errors.Is(err, errNotDir) || errors.Is(err, syscall.ERROR_PATH_NOT_FOUND) || errors.Is(err, windows.ERROR_DIRECTORY)
}
