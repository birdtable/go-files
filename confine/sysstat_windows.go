package confine

import (
	"errors"
	"fmt"
	"io/fs"
	"os"

	"github.com/birdtable/go-files/internal/winapi"
)

// sysStat is os.Stat by opens that let no pipe's server act as the caller (winapi.Stat): a path
// whose links lead to a pipe gives its server who the caller is and nothing it can act as.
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
