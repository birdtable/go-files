package filestest

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// ReadOnly leaves each path, a file, or a folder with every folder and plain file beneath it, as the
// go command leaves a module cache: on Unix without its write bits, so that nothing in such a folder
// can be removed or made, and on Windows with the read-only attribute. It is for a test of a program
// that must remove or replace such a tree, as confine.RemoveAllOwned does. A link, a pipe or anything
// else beneath a folder is left as it is, and no link is followed.
//
// At the test's end, before t.TempDir's folder is removed when the test asked for that folder first,
// each name that is still there gets back the mode it had; one the program removed is no error, and
// one that is now of another kind is left, with all beneath it. ReadOnly fails the test, saying the
// path, for a path that is missing or is itself a link or neither a folder nor a plain file, and for
// a mode the system does not let it change.
//
// It refuses no write for sure: root writes past the bits on Unix, and on Windows a file is made in a
// folder with the attribute as in any other. For a write that must fail, call trusttest.DenyWrite.
func ReadOnly(t testing.TB, paths ...string) {
	t.Helper()
	for _, path := range paths {
		if err := readOnly(t, path); err != nil {
			t.Fatalf("filestest.ReadOnly %s: %v", path, err)
		}
	}
}

// had is a name ReadOnly changed the mode of, and the mode it had.
type had struct {
	name string
	mode fs.FileMode
}

// readOnly is ReadOnly of one path, through a root at its folder. What it changed is put back at the
// test's end by the path made absolute here, as the test may change the working folder.
func readOnly(t testing.TB, path string) (err error) {
	t.Helper()
	abs, err := filepath.Abs(path)
	if err != nil {
		return fmt.Errorf("its absolute path: %w", err)
	}
	dir, base := filepath.Split(abs)
	root, err := os.OpenRoot(dir)
	if err != nil {
		return fmt.Errorf("open its folder: %w", err)
	}
	defer func() { err = errors.Join(err, root.Close()) }()
	switch fi, err := root.Lstat(base); {
	case err != nil:
		return fmt.Errorf("look at it: %w", err)
	case !fi.IsDir() && !fi.Mode().IsRegular():
		return fmt.Errorf("it is neither a folder nor a plain file: %v: %w", fi.Mode(), fs.ErrInvalid)
	}
	var was []had
	t.Cleanup(func() {
		if err := putBack(dir, was); err != nil {
			t.Errorf("filestest.ReadOnly %s: put its modes back: %v", path, err)
		}
	})
	err = fs.WalkDir(root.FS(), base, func(name string, d fs.DirEntry, err error) error {
		if err != nil || !d.IsDir() && !d.Type().IsRegular() {
			return err
		}
		fi, err := d.Info()
		if err != nil {
			return fmt.Errorf("look at %s: %w", name, err)
		}
		was = append(was, had{filepath.FromSlash(name), fi.Mode()})
		return root.Chmod(filepath.FromSlash(name), fi.Mode()&^0o222)
	})
	if err != nil {
		return fmt.Errorf("take its write bits: %w", err)
	}
	return nil
}

// putBack gives each name of was that is still in dir, and of the kind it was, its mode again, a
// folder before what is in it. Beneath a folder that is gone, or is a file or a link by now, it
// looks at nothing, as a name found there is not the tree's.
func putBack(dir string, was []had) (err error) {
	root, err := os.OpenRoot(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("open %s: %w", dir, err)
	}
	defer func() { err = errors.Join(err, root.Close()) }()
	left := ""
	for _, w := range was {
		if left != "" && strings.HasPrefix(w.name, left) {
			continue
		}
		fi, lerr := root.Lstat(w.name)
		if lerr == nil && fi.Mode().Type() == w.mode.Type() {
			lerr = root.Chmod(w.name, w.mode)
		} else {
			left = w.name + string(filepath.Separator)
		}
		if lerr != nil && !errors.Is(lerr, fs.ErrNotExist) {
			err = errors.Join(err, lerr)
		}
	}
	return err
}
