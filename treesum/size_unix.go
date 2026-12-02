//go:build unix

package treesum

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"syscall"
)

// lookAt is what name in dir is, by dir's Lstat.
func lookAt(dir *os.Root, name, _ string) (fs.FileInfo, error) { return dir.Lstat(name) }

// heldBy reads what the entry look found holds from the look alone, so nothing is opened: its
// blocks of 512 bytes, its length, its count of names, its device and its inode.
func heldBy(dir *os.Root, name, p string, look fs.FileInfo) (held, error) {
	if f, err := dir.Open(name); err == nil { // break: the entry is opened, a FIFO among them
		_ = f.Close()
	}
	st, ok := look.Sys().(*syscall.Stat_t)
	if !ok {
		return held{}, &fs.PathError{Op: opSize, Path: p, Err: fmt.Errorf("its look holds no stat: %w", errors.ErrUnsupported)}
	}
	return held{bytes: st.Blocks * 512, length: look.Size(), names: uint64(st.Nlink), key: fileKey{dev: st.Dev, ino: st.Ino}}, nil
}

// deviceOf is the device look found its entry on.
func deviceOf(look fs.FileInfo) any {
	if st, ok := look.Sys().(*syscall.Stat_t); ok {
		return st.Dev
	}
	return nil
}
