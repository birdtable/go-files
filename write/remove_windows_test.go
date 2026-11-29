package write

import (
	"crypto/sha256"
	"os"
	"path/filepath"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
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

// mappedView maps the first byte of path for write, and closes the file's handle and the
// section's: the view outlives both, and a store through it holds no handle open, so no sharing
// mode refuses it.
func mappedView(t *testing.T, path string) []byte {
	t.Helper()
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		t.Fatal(err)
	}
	h, err := windows.CreateFile(p, windows.GENERIC_READ|windows.GENERIC_WRITE,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, nil, windows.OPEN_EXISTING, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	m, err := windows.CreateFileMapping(h, nil, windows.PAGE_READWRITE, 0, 0, nil)
	var at uintptr
	if err == nil {
		at, err = windows.MapViewOfFile(m, windows.FILE_MAP_WRITE, 0, 0, 1)
		_ = windows.CloseHandle(m)
	}
	_ = windows.CloseHandle(h)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = windows.UnmapViewOfFile(at) })
	return unsafe.Slice((*byte)(unsafe.Add(nil, at)), 1) //nolint:gosec // G103: the view MapViewOfFile answered, one byte of it, unmapped at the cleanup
}

// A file stored to through a view mapped for write before RemoveIn, its handles closed, once the
// file was hashed, is never removed: RemoveIn refuses, and the file stays holding the store.
//
// What it costs when this fails: a roll-back removes a file a process that keeps it mapped wrote
// to while it was hashed, which holds what the run never wrote.
func TestRemoveInLeavesAFileStoredToThroughAViewOnceItWasHashed(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	made := filepath.Join(dir, "made")
	put0(t, made, "w")
	view := mappedView(t, made)
	stored := false
	err := RemoveIn(rootAt(t, dir), "made", sha256.Sum256([]byte("w")), stepWith(func(at string) {
		if at == "hashed" {
			view[0], stored = 'X', true
		}
	}))
	t.Logf("native: RemoveIn of a file mapped for write (the store reached: %v): %v", stored, err)
	if err == nil {
		t.Errorf("a file stored to through a view once it was hashed (the store reached: %v): <nil>, and want it refused", stored)
	}
	if _, serr := os.Stat(made); serr != nil {
		t.Errorf("a file stored to through a view once it was hashed: %v, and want it kept", serr)
	}
	alone(t, dir, "made")
}
