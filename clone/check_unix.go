//go:build darwin || linux

package clone

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// check refuses, before anything is made, a src that is not a folder itself, a dst that is there,
// and a dst whose parent is not a folder. Only the systems with a clone look: elsewhere Tree answers
// ErrNoClone without a look at either path.
func check(src, dst string) error {
	info, err := os.Lstat(src)
	if err != nil {
		return fmt.Errorf("clone: %w", err)
	}
	if !info.IsDir() {
		return fmt.Errorf("clone: %s is a %s, not a folder", src, kind(info.Mode()))
	}
	if _, err := os.Lstat(dst); err == nil {
		return fmt.Errorf("clone: %s: %w", dst, fs.ErrExist)
	} else if !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("clone: %w", err)
	}
	parent := filepath.Dir(dst)
	if pinfo, err := os.Stat(parent); err != nil {
		return fmt.Errorf("clone: dst's parent: %w", err)
	} else if !pinfo.IsDir() {
		return fmt.Errorf("clone: dst's parent %s is not a folder", parent)
	}
	return nil
}

// kind names what a mode is, for an error.
func kind(m fs.FileMode) string {
	switch {
	case m&fs.ModeSymlink != 0:
		return "symlink"
	case m.IsRegular():
		return "file"
	case m&fs.ModeNamedPipe != 0:
		return "FIFO"
	case m&fs.ModeSocket != 0:
		return "socket"
	case m&fs.ModeDevice != 0:
		return "device"
	default:
		return "file of mode " + m.String()
	}
}
