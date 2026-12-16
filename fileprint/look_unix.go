//go:build unix

package fileprint

import (
	"encoding/binary"
	"io/fs"
	"os"
	"path/filepath"
	"syscall" //nolint:depguard // arch.ports.24: fileprint reads a Unix stat's device, inode and change time so a caller names no system call; go-files is the platform library that holds them
	"time"
)

// system is how a print looks on Unix: os.Stat, which follows a link at the path as the read of a
// fact from it does, and the identity idFrom reads from its answer.
func system() *looker { return &looker{stat: os.Stat, id: idFrom} }

// absolute is path made absolute as the kernel would read it now: a relative path is joined as text
// to the working folder's own path with every link in it followed, and nothing is cleaned, so a link
// before a .. is still followed before the .. is taken, as clone's resolved does. The path itself is
// not resolved: a link at it, or one on the way, is followed at each look, so one turned to another
// moves the print. Where the working folder cannot be read, path is answered as it is, and a print
// holding it is written as one that has moved.
func absolute(path string) string {
	if path == "" || filepath.IsAbs(path) {
		return path
	}
	wd, err := os.Getwd()
	if err == nil {
		wd, err = filepath.EvalSymlinks(wd)
	}
	if err != nil {
		return path
	}
	return wd + string(filepath.Separator) + path
}

// sysID is what a Unix stat gives besides the portable fields: the device and inode, which a file
// renamed over the path changes, and the change time, which no program can set back.
type sysID struct {
	dev, ino uint64
	change   time.Time
}

func (a sysID) same(b sysID) bool {
	return a.dev == b.dev && a.ino == b.ino && a.change.Equal(b.change)
}

func idFrom(fi fs.FileInfo) sysID {
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok {
		return sysID{}
	}
	return sysID{dev: bits(st.Dev), ino: bits(st.Ino), change: changed(st)}
}

// bits is a device or inode number as its 64 bits, whichever integer type this system's stat gives
// it: a signed one, as macOS's int32 device, is taken as its bits, so equal numbers stay equal.
func bits[T ~int32 | ~uint32 | ~int64 | ~uint64](v T) uint64 { return uint64(v) }

// changed is the change time, by which a print settles where it is later than the modification time.
func (a sysID) changed() time.Time { return a.change }

// idEncodes is whether MarshalBinary writes a settled print's paths: on Unix it does.
const idEncodes = true

// put appends the identity to an encoding: the device and inode, and the change time.
func (a sysID) put(b []byte) []byte {
	b = binary.AppendUvarint(b, a.dev)
	b = binary.AppendUvarint(b, a.ino)
	return putTime(b, a.change)
}

// readID takes an identity put wrote from the front of r.
func readID(r *reader) (sysID, bool) {
	dev, ok := r.uvarint()
	if !ok {
		return sysID{}, false
	}
	ino, ok := r.uvarint()
	if !ok {
		return sysID{}, false
	}
	change, ok := r.time()
	return sysID{dev: dev, ino: ino, change: change}, ok
}
