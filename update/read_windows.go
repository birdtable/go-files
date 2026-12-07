package update

import (
	"errors"
	"fmt"
	"io"
	"io/fs"

	"github.com/birdtable/go-files/internal/winapi"
	"github.com/birdtable/go-files/nowait"
)

// readFile reads path as nowait.Read does, uncapped, through winapi.OpenFolder's open: CreateFile
// asking for identification alone, a link at any component followed, so a pipe's server it
// reaches through a link may learn who the caller is and act as it in nothing. What opened as
// anything but a regular file is refused as nowait.Read refuses it, an *fs.PathError naming path
// and matching nowait.ErrNotRegular, and nothing is read from it.
func readFile(path string) (b []byte, err error) {
	f, err := winapi.OpenFolder(path)
	if err != nil {
		return nil, err
	}
	defer func() {
		if cerr := f.Close(); cerr != nil {
			b, err = nil, errors.Join(err, cerr)
		}
	}()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, &fs.PathError{Op: "read", Path: path, Err: fmt.Errorf("%s: %w", info.Mode().Type(), nowait.ErrNotRegular)}
	}
	return io.ReadAll(f)
}
