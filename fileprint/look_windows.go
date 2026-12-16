//go:build windows

package fileprint

import (
	"io/fs"
	"os"
	"time"

	"github.com/birdtable/go-files/internal/winapi"
)

// system is how a print looks on Windows: winapi.StatShared, os.Stat by a handle opened with the
// quality of service that keeps a named pipe's server reached on the way from acting as the caller,
// sharing read, write and delete so it refuses no other program's write, delete or POSIX rename
// (a MoveFileEx rename over the path is refused while it is open, whatever it shares), closed
// before it answers,
// and the identity idFrom keeps of its answer.
func system() *looker { return &looker{stat: winapi.StatShared, id: idFrom} }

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
