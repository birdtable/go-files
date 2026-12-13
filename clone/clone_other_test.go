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

// What it costs when this fails: on a system Tree has no clone for, it copies, makes a dst, or
// answers an error a caller cannot tell from a failure, so the caller does not copy instead.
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
}
