package appdirs

import (
	"os"

	"github.com/birdtable/go-files/internal/fileid"
	"github.com/birdtable/go-files/internal/winapi"
)

// indexAtPath opens path for its file index alone, following its links (onWay compares the resolved
// path by file ID), by winapi.OpenSame, which refuses `changed` where what it opened is not the file
// held, the one the caller looked at. It then refuses a no-index volume with fileid.ErrNoFileIndex
// (one value with write.ErrNoFileIndex, so errors.Is holds with it): a temp folder on a WebDAV or SMB
// drive or on ReFS, where os.SameFile cannot tell two folders apart, is not read as holding or not
// holding one it is kept apart from.
func indexAtPath(path string, held os.FileInfo, name string, changed error) error {
	f, err := winapi.OpenSame(path, held, changed)
	if err != nil {
		return err
	}
	defer f.Close() //nolint:errcheck // read only; the file index was already read
	return fileid.Check(f, name, false)
}
