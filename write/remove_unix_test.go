//go:build !windows

package write

import (
	"crypto/sha256"
	"errors"
	"io/fs"
	"os"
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

// A file written to through a descriptor opened before RemoveIn, once the file was hashed, is
// never removed: its last look finds the file's change time moved and refuses with ErrChanged.
// The write keeps the size, so the change time alone tells it.
//
// What it costs when this fails: a roll-back removes a file another process wrote to in place
// while it was hashed, which holds what the run never wrote.
func TestRemoveInLeavesAFileWrittenToOnceItWasHashed(t *testing.T) {
	t.Parallel()
	dir, err, wrote := writeAtHashed(t)
	if wrote != nil {
		t.Fatalf("the write at the seam: %v", wrote)
	}
	if !errors.Is(err, ErrChanged) {
		t.Errorf("a file written to once it was hashed: %v, and want ErrChanged", err)
	}
	holds(t, filepath.Join(dir, "made"), "X")
	alone(t, dir, "made")
}

// A file renamed away once RemoveIn's last look found it, before the removal, is ErrChanged with
// fs.ErrNotExist, as a file that is not there is.
//
// What it costs when this fails: a roll-back is told the os package's not-exist, not that the
// file changed, and a caller that tests for ErrChanged misses it.
func TestRemoveInSaysAFileGoneBeforeTheRemovalChanged(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	made := filepath.Join(dir, "made")
	put0(t, made, "w")
	var moved error
	err := RemoveIn(rootAt(t, dir), "made", sha256.Sum256([]byte("w")), stepWith(func(at string) {
		if at == "looked" {
			moved = os.Rename(made, filepath.Join(dir, "away"))
		}
	}))
	if moved != nil {
		t.Fatalf("the rename at the seam: %v", moved)
	}
	if !errors.Is(err, ErrChanged) || !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a file renamed away before the removal: %v, and want ErrChanged with fs.ErrNotExist", err)
	}
	holds(t, filepath.Join(dir, "away"), "w")
	alone(t, dir, "away")
}
