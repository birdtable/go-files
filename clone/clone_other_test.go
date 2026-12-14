//go:build !darwin && !linux

package clone_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/birdtable/go-files/clone"
)

// What it costs when this fails: on a system Tree has no clone for, it copies, makes a dst, answers
// an error a caller cannot tell from a failure, so the caller does not copy instead, or looks at a
// path first, which on Windows a planted link turns into an open of another account's named pipe.
func TestTreeAnswersErrNoCloneWhereTheSystemHasNoClone(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	src, dst := filepath.Join(dir, "src"), filepath.Join(dir, "dst")
	if err := os.Mkdir(src, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "a"), []byte("a"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := clone.Tree(t.Context(), src, dst); !errors.Is(err, clone.ErrNoClone) || !errors.Is(err, errors.ErrUnsupported) {
		t.Errorf("Tree: %v, want ErrNoClone wrapping errors.ErrUnsupported", err)
	}
	if _, err := os.Lstat(dst); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("Tree left dst %s (%v), want none", dst, err)
	}
	// Neither path is looked at: a src that is not there, and a dst in a parent that is not there,
	// answer ErrNoClone as the tree does, not the lookup's error.
	for _, c := range [][2]string{
		{filepath.Join(dir, "none"), filepath.Join(dir, "f")},
		{src, filepath.Join(dir, "none", "g")},
	} {
		if err := clone.Tree(t.Context(), c[0], c[1]); !errors.Is(err, clone.ErrNoClone) || errors.Is(err, fs.ErrNotExist) {
			t.Errorf("Tree(%s, %s): %v, want ErrNoClone before any look", c[0], c[1], err)
		}
	}
}
