package write

import (
	"crypto/sha256"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

// The IfHolds limit on Windows, row by row: between a try's look and its rename (the step
// "renaming") another program renames its own file over the name, moves the held file away and
// puts another there, or removes the held file, and the rename replaces what is at the name, or
// makes the name again, with nil answered. No rename there refuses unless the file it replaces is
// a given one, and the held file shares delete, as the POSIX rename over it needs, so each move
// gets in, and after the rename the held handle reads the same whether the try's rename or the
// other program's move took the name from it.
//
// What it costs when this fails: the IfHolds doc, its README row and the changelog name a limit the
// code no longer has, or has otherwise, and a caller reads a promise the code does not keep.
func TestIfHoldsLimitAMoveBetweenATrysLookAndItsRenameIsReplacedUnseen(t *testing.T) {
	t.Parallel()
	for _, row := range []struct {
		name string
		move func(dir, path string) error
		left []string // the names the folder holds after, beside app.toml
	}{
		{"another program's file renamed over the name", func(_, path string) error {
			return File(path, []byte("theirs"))
		}, nil},
		{"the held file moved away and another put at the name", func(dir, path string) error {
			if err := os.Rename(path, filepath.Join(dir, "moved")); err != nil {
				return err
			}
			return os.WriteFile(path, []byte("theirs"), 0o600)
		}, []string{"moved"}},
		{"the held file removed", func(_, path string) error {
			return os.Remove(path)
		}, nil},
	} {
		t.Run(row.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			path := filepath.Join(dir, "app.toml")
			put0(t, path, "old")
			var moved error
			tried := false
			err := File(path, []byte("new"), IfHolds(sha256.Sum256([]byte("old"))), stepWith(func(at string) {
				if at == "renaming" && !tried {
					tried = true
					moved = row.move(dir, path)
				}
			}))
			if !tried {
				t.Fatal("the write never reached the step \"renaming\"")
			}
			t.Logf("native: %s at the rename: %v; the write answered %v", row.name, moved, err)
			if moved != nil {
				t.Errorf("%s at the rename: %v, and want it done: the held file shares delete", row.name, moved)
			}
			if err != nil {
				t.Errorf("%s at the rename: the write answered %v, and want nil, the limit the IfHolds doc names", row.name, err)
			}
			holds(t, path, "new")
			if row.left != nil {
				holds(t, filepath.Join(dir, "moved"), "old")
			}
			alone(t, dir, append([]string{"app.toml"}, row.left...)...)
		})
	}
}

// The IfHolds limit for a view: another program maps the old file writable before the write and
// closes its handles, so the share check, which counts handles alone, does not see it. A store
// through the view and its unmap, both between a try's look and its rename, are written over with
// nil answered. A store through a view still mapped at the rename has the rename denied, and the
// try after it hashes again and refuses the store with ErrChanged.
//
// What it costs when this fails: the IfHolds doc, its README row and the changelog say what a
// store through a mapping gets, and the code does otherwise, so a caller that shares a file with a
// program that maps it reads a promise the code does not keep.
func TestIfHoldsLimitAStoreThroughAViewMappedBeforeTheWrite(t *testing.T) {
	t.Parallel()
	for _, row := range []struct {
		name  string
		unmap bool
	}{
		{"stored and unmapped at the rename", true},
		{"stored at the rename and still mapped", false},
	} {
		t.Run(row.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			path := filepath.Join(dir, "app.toml")
			put0(t, path, "old")
			view, unmap := viewOf(t, path)
			tried := false
			err := File(path, []byte("new"), IfHolds(sha256.Sum256([]byte("old"))), stepWith(func(at string) {
				if at == "renaming" && !tried {
					tried = true
					view[0] = 'X'
					if row.unmap {
						unmap()
					}
				}
			}))
			unmap()
			if !tried {
				t.Fatal("the write never reached the step \"renaming\"")
			}
			t.Logf("native: a view %s: the write answered %v", row.name, err)
			if row.unmap {
				if err != nil {
					t.Errorf("a view %s: the write answered %v, and want nil, the limit the IfHolds doc names", row.name, err)
				}
				holds(t, path, "new")
			} else {
				if !errors.Is(err, ErrChanged) {
					t.Errorf("a view %s: the write answered %v, and want ErrChanged", row.name, err)
				}
				holds(t, path, "Xld")
			}
			alone(t, dir, "app.toml")
		})
	}
}

// viewOf maps the first byte of path for write and closes the file's handle and the section's, as
// mappedView does, and answers the view with its unmap, which unmaps once however often it is
// called, so a later call never unmaps an address another mapping has taken since.
func viewOf(t *testing.T, path string) ([]byte, func()) {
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
	var once sync.Once
	unmap := func() { once.Do(func() { _ = windows.UnmapViewOfFile(at) }) }
	t.Cleanup(unmap)
	return unsafe.Slice((*byte)(unsafe.Add(nil, at)), 1), unmap //nolint:gosec // G103: the view MapViewOfFile answered, one byte of it, unmapped once
}
