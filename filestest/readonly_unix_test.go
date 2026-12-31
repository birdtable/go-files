//go:build unix

package filestest_test

import (
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"testing"

	"github.com/birdtable/go-files/filestest"
)

// On Unix a plain os.RemoveAll of the tree ReadOnly left is refused and removes nothing of it.
//
// What it costs when this fails: a test that a program removes a module cache passes with a program
// that calls os.RemoveAll, which leaves the real one behind.
func TestReadOnlyLeavesATreeAPlainRemoveCannotTake(t *testing.T) {
	t.Parallel()
	tree := filepath.Join(t.TempDir(), "mod")
	cache(t, tree)
	filestest.ReadOnly(t, tree)
	if os.Geteuid() == 0 { //nolint:forbidigo // arch.ports.24: go-files is the platform library; root removes past the bits, so the refusal has nothing to show
		return
	}
	left := modes(t, tree)
	if err := os.RemoveAll(tree); !errors.Is(err, fs.ErrPermission) {
		t.Errorf("os.RemoveAll of the tree: %v, and want it refused", err)
	}
	if now := modes(t, tree); !maps.Equal(now, left) {
		t.Errorf("after the refused os.RemoveAll the tree holds %v, and want %v", now, left)
	}
}
