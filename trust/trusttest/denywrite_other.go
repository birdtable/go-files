//go:build !windows

package trusttest

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
)

// writesStill is why DenyWrite's skip says this account may still write a path it shut: on Unix,
// root, or on macOS an account an access list lets in.
const writesStill = "as root does on Unix and an account a list lets in"

// shutMode is a path DenyWrite shut: was, as it was before, old, its mode then, shut, the mode set in
// its place, undo, which sets old again, and back whether it was. held is the file, open until the
// end, so that no file made once it is removed is given its inode number, by which the two would be
// taken for one; it is nil for a folder, and for a file this account cannot read.
type shutMode struct {
	path      string
	was       fs.FileInfo
	old, shut fs.FileMode
	undo      func() error
	back      bool
	held      *os.File
}

// denyWrite clears path's three write bits, and is the put that sets the mode it had.
func denyWrite(path string) (put func(end bool) error, err error) {
	was, err := os.Stat(path)
	if err != nil {
		return nil, fmt.Errorf("its mode: %w", err)
	}
	m := &shutMode{path: path, was: was, old: was.Mode() & (fs.ModePerm | special)}
	m.shut = m.old &^ 0o222
	if m.shut == m.old {
		return nil, errShut
	}
	if was.Mode().IsRegular() {
		if f, err := openRead(path); err == nil {
			m.held = f
		}
	}
	if m.undo, err = chmod(path, m.old, m.shut); err != nil {
		return nil, errors.Join(err, letGo(m.held))
	}
	return func(end bool) error {
		err := m.put(end)
		if end {
			err = errors.Join(err, letGo(m.held))
			m.held = nil
		}
		return err
	}, nil
}

// put sets the mode m's path had, on the file it was read from alone: at the test's end, end,
// whatever the mode is by then, and before it only where the mode is still the one set here. A mode
// of no bit at all is a later Deny's, which holds until the test's end. Once put back, the end sets
// the mode again only where it is found shut again, as a later change's own put leaves it. A file
// another was put in place of is gone, as a removed one is, and has nothing to put back; a folder
// that another was put in place of is errSwapped.
func (m *shutMode) put(end bool) error {
	info, err := os.Stat(m.path)
	if err != nil {
		return fmt.Errorf("its mode: %w", err)
	}
	now := info.Mode() & (fs.ModePerm | special)
	switch {
	case !os.SameFile(m.was, info):
		if m.was.IsDir() && !m.back {
			return errSwapped
		}
		return nil
	case m.back && now != m.shut, !end && now&fs.ModePerm == 0:
		return nil
	case !end && now != m.shut && now != m.old:
		return errSince
	}
	if err := m.undo(); err != nil {
		return err
	}
	m.back = true
	return nil
}

// letGo closes f, where there is one.
func letGo(f *os.File) error {
	if f == nil {
		return nil
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("letting the file go: %w", err)
	}
	return nil
}

// tryWrite is nil where this account may write path: a file by an open to write, which writes
// nothing, and a folder by a file made in it, whose name it is, for the caller to remove.
func tryWrite(path string) (made string, err error) {
	info, err := os.Stat(path)
	if err != nil {
		return "", fmt.Errorf("is it a folder: %w", err)
	}
	if !info.IsDir() {
		return "", openWrite(path)
	}
	f, err := os.CreateTemp(path, "trusttest-*")
	if err != nil {
		return "", fmt.Errorf("make a file in it: %w", err)
	}
	return f.Name(), f.Close()
}
