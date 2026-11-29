package write

import (
	"path/filepath"
	"testing"
)

// A file put at the name once the file there was hashed is never removed: the handle RemoveIn
// hashed through shares no delete, so the swap is refused, and the file hashed is the one removed.
//
// What it costs when this fails: a roll-back removes a file another process put at the name
// between the hash and the removal, which it never hashed.
func TestRemoveInLeavesAFileSwappedInOnceTheNameWasHashed(t *testing.T) {
	t.Parallel()
	dir, err, swap := swapAtHashed(t)
	if swap == nil {
		t.Errorf("a rename over the file RemoveIn holds was let through, and RemoveIn answered %v", err)
	}
	if err != nil {
		t.Errorf("a swap Windows refused: %v, and want the file hashed removed", err)
	}
	holds(t, filepath.Join(dir, "other"), "o")
	alone(t, dir, "other")
}

// A file another process holds open to write is refused, and kept as it was: RemoveIn's open
// shares read alone, so it is refused before anything is hashed, and the write never comes.
//
// What it costs when this fails: a roll-back removes a file another process may write to in place
// while it is hashed.
func TestRemoveInLeavesAFileWrittenToOnceItWasHashed(t *testing.T) {
	t.Parallel()
	dir, err, wrote := writeAtHashed(t)
	if wrote != nil {
		t.Errorf("the write at the seam: %v", wrote)
	}
	if err == nil {
		t.Error("a file held open to write: <nil>, and want it refused")
	}
	holds(t, filepath.Join(dir, "made"), "w")
	alone(t, dir, "made")
}
