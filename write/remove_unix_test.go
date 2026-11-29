//go:build !windows

package write

import (
	"crypto/sha256"
	"errors"
	"path/filepath"
	"testing"
)

// RemoveIn refuses a pipe at the name, not as ErrChanged, at once and without reading it. Windows
// puts no pipe in a folder.
//
// What it costs when this fails: a roll-back waits for ever on a pipe a person put at the name.
func TestRemoveInRefusesAPipeAtTheName(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	mkfifo(t, filepath.Join(dir, "pipe"))
	err := RemoveIn(rootAt(t, dir), "pipe", sha256.Sum256(nil))
	if err == nil || errors.Is(err, ErrChanged) {
		t.Errorf("a pipe at the name: %v, and want a refusal that is not ErrChanged", err)
	}
	alone(t, dir, "pipe", "pipe.held")
}

// A file put at the name once the file there was hashed is never removed: RemoveIn's last look
// finds another file and refuses with ErrChanged.
//
// What it costs when this fails: a roll-back removes a file another process put at the name
// between the hash and the removal, which it never hashed.
func TestRemoveInLeavesAFileSwappedInOnceTheNameWasHashed(t *testing.T) {
	t.Parallel()
	dir, err, swap := swapAtHashed(t)
	if swap != nil {
		t.Fatalf("the swap at the seam: %v", swap)
	}
	if !errors.Is(err, ErrChanged) {
		t.Errorf("a file swapped in once the name was hashed: %v, and want ErrChanged", err)
	}
	holds(t, filepath.Join(dir, "made"), "o")
	alone(t, dir, "made")
}
