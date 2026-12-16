//go:build darwin || linux

package clone

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// check refuses, before anything is made, a src that is not a folder itself, a dst inside src or a
// src inside dst, a dst that is there, and a dst whose parent is not a folder. Only the systems with
// a clone look: elsewhere Tree answers ErrNoClone without a look at either path.
func check(src, dst string) error {
	info, err := os.Lstat(src)
	if err != nil {
		return fmt.Errorf("clone: %w", err)
	}
	if !info.IsDir() {
		return fmt.Errorf("clone: %s is a %s, not a folder", src, kind(info.Mode()))
	}
	if err := apart(src, dst); err != nil {
		return err
	}
	if _, err := os.Lstat(dst); err == nil {
		return fmt.Errorf("clone: %s: %w", dst, fs.ErrExist)
	} else if !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("clone: %w", err)
	}
	parent, _ := split(dst)
	if pinfo, err := os.Stat(parent); err != nil {
		return fmt.Errorf("clone: dst's parent: %w", err)
	} else if !pinfo.IsDir() {
		return fmt.Errorf("clone: dst's parent %s is not a folder", parent)
	}
	return nil
}

// apart refuses a dst inside src, a src inside dst, and the two as one folder, once both are
// resolved: src through every link in its path, and dst, which is not there yet, through its
// parent's. A src inside dst, or one with it, matches fs.ErrExist too, as dst is there.
func apart(src, dst string) error {
	s, err := resolved(src)
	if err != nil {
		return fmt.Errorf("clone: %w", err)
	}
	var d string
	if parent, base := split(dst); base == "." || base == ".." {
		// dst names a folder that is there, which check refuses after; it is judged as that folder.
		if d, err = resolved(dst); err != nil {
			return fmt.Errorf("clone: %w", err)
		}
	} else {
		p, err := resolved(parent)
		if err != nil {
			return fmt.Errorf("clone: dst's parent: %w", err)
		}
		d = filepath.Join(p, base)
	}
	switch {
	case s == d:
		return fmt.Errorf("clone: src %s and dst %s are one folder: %w", src, dst, fs.ErrExist)
	case within(d, s):
		return fmt.Errorf("clone: src %s is inside dst %s: %w", src, dst, fs.ErrExist)
	case within(s, d):
		return fmt.Errorf("clone: dst %s is inside src %s", dst, src)
	}
	return nil
}

// resolved answers p made absolute with every link in it followed, in the order the kernel follows
// them: a link before a .. is followed before the .. is taken, so a/link/../s is the sibling s of the
// folder link names, not a/s. Nothing cleans p as text first, as filepath.Abs and filepath.Dir would:
// a relative p is joined as text to the working folder's own resolved path.
func resolved(p string) (string, error) {
	abs := p
	if !filepath.IsAbs(p) {
		wd, err := os.Getwd()
		if err == nil {
			wd, err = filepath.EvalSymlinks(wd)
		}
		if err != nil {
			return "", fmt.Errorf("resolving %s: %w", p, err)
		}
		abs = wd + string(filepath.Separator) + p
	}
	r, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return "", fmt.Errorf("resolving %s: %w", p, err)
	}
	return r, nil
}

// split answers dst's parent and its last name as dst spells them, trailing separators aside, with
// nothing cleaned away: filepath.Dir cleans as text, and would take link/.. out of a/link/../d before
// the kernel follows link.
func split(dst string) (parent, base string) {
	sep := string(filepath.Separator)
	d := dst
	for len(d) > 1 && strings.HasSuffix(d, sep) {
		d = d[:len(d)-1]
	}
	switch i := strings.LastIndex(d, sep); {
	case d == "":
		return ".", "."
	case i < 0:
		return ".", d
	case i == 0:
		return sep, d[1:]
	default:
		return d[:i], d[i+1:]
	}
}

// within reports whether p, a clean absolute path, is beneath the folder outer, another.
func within(outer, p string) bool {
	rel, err := filepath.Rel(outer, p)
	return err == nil && rel != "." && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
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
