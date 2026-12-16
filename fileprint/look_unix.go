//go:build unix

package fileprint

import (
	"io/fs"
	"os"
	"syscall" //nolint:depguard // arch.ports.24: fileprint reads a Unix stat's device, inode and change time so a caller names no system call; go-files is the platform library that holds them
	"time"
)

// system is how a print looks on Unix: os.Stat, which follows a link at the path as the read of a
// fact from it does, and the identity idFrom reads from its answer.
func system() *looker { return &looker{stat: os.Stat, id: idFrom} }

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
