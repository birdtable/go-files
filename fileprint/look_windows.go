//go:build windows

package fileprint

import (
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/birdtable/go-files/internal/winapi"
)

// system is how a print looks on Windows: winapi.Stat, os.Stat by a handle opened with the quality
// of service that keeps a named pipe's server reached on the way from acting as the caller, closed
// before it answers, and the identity idFrom keeps of its answer.
func system() *looker { return &looker{stat: winapi.Stat, id: idFrom} }

// absolute is path made absolute as Windows reads it, by filepath.Abs: Windows takes a .. out as
// text before it follows any link, so cleaning the joined path loses nothing. Where that fails, path
// is answered as it is.
func absolute(path string) string {
	if path == "" {
		return path
	}
	if abs, err := filepath.Abs(path); err == nil {
		return abs
	}
	return path
}

// sysID is the stat itself on Windows: read from a handle, it holds the file's volume serial and
// index, which os.SameFile compares without opening the file again, and a file renamed over the
// path changes.
type sysID struct{ fi fs.FileInfo }

func (a sysID) same(b sysID) bool {
	if a.fi == nil || b.fi == nil {
		return a.fi == nil && b.fi == nil
	}
	return os.SameFile(a.fi, b.fi)
}

func idFrom(fi fs.FileInfo) sysID { return sysID{fi: fi} }

// changed is the zero time: a Windows stat gives no change time, so a print settles by the
// modification time alone.
func (sysID) changed() time.Time { return time.Time{} }

// idEncodes is whether MarshalBinary writes a settled print's paths: on Windows it never does. A
// Windows stat does not hand out the volume serial and file index that os.SameFile compares, so
// every print is written as one that has moved.
const idEncodes = false

// put is never called on Windows, where idEncodes is false.
func (sysID) put(b []byte) []byte { return b }

// readID reads no identity: MarshalBinary writes no settled print on Windows.
func readID(*reader) (sysID, bool) { return sysID{}, false }
