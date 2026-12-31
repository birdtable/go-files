package confine_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/birdtable/go-files/confine"
	"github.com/birdtable/go-files/filestest"
)

// RemoveAllOwned removes, on each system, the tree filestest.ReadOnly leaves, and ReadOnly takes a
// tree that is gone at the test's end for no error.
//
// What it costs when this fails: a program's test that calls ReadOnly and then the remove we tell it
// to call is red on some system, with nothing wrong in the program.
func TestRemoveAllOwnedRemovesTheTreeReadOnlyLeaves(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	sub := filepath.Join(dir, "mod", "sub")
	if err := os.MkdirAll(sub, 0o750); err != nil {
		t.Fatal(err)
	}
	filestest.WriteFile(t, filepath.Join(dir, "mod", "go.mod"), []byte("module m\n"))
	filestest.WriteFile(t, filepath.Join(sub, "a.go"), []byte("package a\n"))
	filestest.ReadOnly(t, filepath.Join(dir, "mod"))

	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := errors.Join(confine.RemoveAllOwned(root, "mod"), root.Close()); err != nil {
		t.Errorf("RemoveAllOwned of the tree ReadOnly left: %v", err)
	}
	if _, err := os.Lstat(filepath.Join(dir, "mod")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the tree after RemoveAllOwned: %v, and want nothing there", err)
	}
}
