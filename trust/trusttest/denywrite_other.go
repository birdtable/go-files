//go:build !windows

package trusttest

import (
	"fmt"
	"io/fs"
	"os"
)

// writesStill is why DenyWrite's skip says this account may still write a path it shut: on Unix,
// root, or on macOS an account an access list lets in.
const writesStill = "as root does on Unix and an account a list lets in"

// denyWrite clears path's three write bits, and is the put that sets the mode it had: at the
// test's end, end, whatever the mode is by then, and before it only where the mode is still the
// one set here. A mode of no bit at all is a later Deny's, which holds until the test's end. Once
// put back, the mode is set again only where it is found shut again, as a later change's own put
// leaves it.
func denyWrite(path string) (put func(end bool) error, err error) {
	old, err := modeOf(path)
	if err != nil {
		return nil, err
	}
	shut := old &^ 0o222
	if shut == old {
		return nil, errShut
	}
	undo, err := chmod(path, old, shut)
	if err != nil {
		return nil, err
	}
	back := false
	return func(end bool) error {
		now, err := modeOf(path)
		switch {
		case back && (err != nil || now != shut):
			return nil
		case err != nil:
			return err
		case !end && now != shut && now != old:
			if now&fs.ModePerm == 0 {
				return nil
			}
			return errSince
		}
		if err := undo(); err != nil {
			return err
		}
		back = true
		return nil
	}, nil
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
