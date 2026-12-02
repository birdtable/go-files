//go:build unix

package fileid

import (
	"fmt"
	"os"
	"syscall"
)

// of is f's device and inode, from its fstat.
func of(f *os.File) (ID, error) {
	fi, err := f.Stat()
	if err != nil {
		return ID{}, err
	}
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok {
		return ID{}, fmt.Errorf("the stat is %T, not a *syscall.Stat_t", fi.Sys())
	}
	return ID{Dev: bits(st.Dev), Ino: bits(st.Ino)}, nil
}

// bits is a device or inode number as its 64 bits, whichever integer type this system's stat gives
// it: a signed one, as macOS's int32 device, is taken as its bits, so equal numbers stay equal.
func bits[T ~int32 | ~uint32 | ~int64 | ~uint64](v T) uint64 { return uint64(v) }
