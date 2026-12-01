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
// other program's move took the name from it. The same share lets in the fourth entry, not a move,
// in its own row below: another program's FILE_SUPERSEDE open, which empties the held file in place.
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

// Another program's open of the held file with the disposition FILE_SUPERSEDE, made between a try's
// look and its rename (the step "renaming"), with all three shares. A supersede replaces the file's
// bytes in place, as an overwrite does, but asks DELETE where every other open that changes the bytes
// asks write, and the held file shares delete, as the POSIX rename over it needs, and no write. Win32's
// CreateFile never asks it: this is a native caller's open, or one an SMB server makes for a client.
// NTFS lets it in, so the open empties the held file after the try hashed it, the rename replaces the
// emptied file, and nil is answered: the IfHolds doc names it in the limit, and its native line says
// what this Windows answers.
//
// What it costs when this fails: the IfHolds doc, its README row and the changelog name a limit the
// code no longer has, or has otherwise, and a caller reads a promise the code does not keep.
func TestIfHoldsLimitASupersedeOfTheHeldFileAtTheRenameEmptiesItUnseen(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := filepath.Join(dir, "app.toml")
	put0(t, path, "old")
	d, err := os.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	var superseded error
	tried := false
	err = File(path, []byte("new"), IfHolds(sha256.Sum256([]byte("old"))), stepWith(func(at string) {
		if at == "renaming" && !tried {
			tried = true
			if h, err := supersede(d, "app.toml"); err != nil {
				superseded = err
			} else {
				_ = windows.CloseHandle(h)
			}
		}
	}))
	if !tried {
		t.Fatal("the write never reached the step \"renaming\"")
	}
	t.Logf("native: a supersede of the held file at the rename: %v; the write answered %v", superseded, err)
	if superseded != nil {
		t.Errorf("a supersede of the held file at the rename: %v, and want nil, the limit's fourth entry: a refusal means the doc names a limit this Windows does not have", superseded)
	}
	if err != nil {
		t.Errorf("the write answered %v, and want nil: the rename replaces the emptied file unseen", err)
	}
	holds(t, path, "new")
	alone(t, dir, "app.toml")
}

// supersede opens name in the folder open at d as a native caller does with the disposition
// FILE_SUPERSEDE, asking DELETE alone and sharing all three, and answers NtCreateFile's NTSTATUS.
func supersede(d *os.File, name string) (windows.Handle, error) {
	u, err := windows.NewNTUnicodeString(name)
	if err != nil {
		return 0, err
	}
	attrs := windows.OBJECT_ATTRIBUTES{Length: uint32(unsafe.Sizeof(windows.OBJECT_ATTRIBUTES{})), RootDirectory: windows.Handle(d.Fd()), ObjectName: u, Attributes: windows.OBJ_CASE_INSENSITIVE}
	var h windows.Handle
	err = windows.NtCreateFile(&h, windows.DELETE|windows.SYNCHRONIZE, &attrs, &windows.IO_STATUS_BLOCK{}, nil, 0,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, windows.FILE_SUPERSEDE,
		windows.FILE_NON_DIRECTORY_FILE|windows.FILE_OPEN_REPARSE_POINT|windows.FILE_SYNCHRONOUS_IO_NONALERT, 0, 0)
	return h, err
}

// A section another program made writable on the file before the write, its file handle closed, is
// held as a handle open to write is, whether a view of it is mapped before the write or only later:
// the share check counts a writable section, so each try's open, which shares no write, is denied,
// tried again for about 635 ms and refused with that denial, and the old file stays. While a try
// holds the file, no section can be made writable on it, as that needs an open to write, which the
// held file denies, so no store through a view gets between a try's look and its rename. CI shows
// this on NTFS.
//
// What it costs when this fails: a program that keeps the file mapped writable, or keeps a writable
// section to map later, stores through the view between a try's look and its rename, and the write
// replaces its bytes with nil answered.
func TestIfHoldsHoldsAViewMappedWritable(t *testing.T) {
	t.Parallel()
	t.Run("mapped before the write", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		path := filepath.Join(dir, "app.toml")
		put0(t, path, "old")
		view, unmap, err := viewOf(t, path)
		if err != nil {
			t.Fatal(err)
		}
		renaming := false
		err = File(path, []byte("new"), IfHolds(sha256.Sum256([]byte("old"))), stepWith(func(at string) {
			if at == "renaming" {
				renaming, view[0] = true, 'X'
			}
		}))
		unmap()
		t.Logf("native: a view mapped writable before the write: the write answered %v", err)
		if renaming {
			t.Error("a try reached its rename with a view mapped writable: its open did not deny the view")
		}
		if !errors.Is(err, windows.ERROR_SHARING_VIOLATION) {
			t.Errorf("a view mapped writable before the write: %v, and want ERROR_SHARING_VIOLATION, the try's open denied", err)
		}
		holds(t, path, "old")
		alone(t, dir, "app.toml")
	})
	t.Run("a section made before the write, mapped at the rename", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		path := filepath.Join(dir, "app.toml")
		put0(t, path, "old")
		section, _, err := sectionOf(t, path)
		if err != nil {
			t.Fatal(err)
		}
		var mapped error
		renaming := false
		err = File(path, []byte("new"), IfHolds(sha256.Sum256([]byte("old"))), stepWith(func(at string) {
			if at == "renaming" && !renaming {
				renaming = true
				var view []byte
				var unmap func()
				if view, unmap, mapped = mapOf(t, section); mapped == nil {
					view[0] = 'X'
					unmap()
				}
			}
		}))
		t.Logf("native: a section made writable before the write, its file handle closed: a try reached its rename %v, the map there %v; the write answered %v", renaming, mapped, err)
		if renaming {
			t.Errorf("a try reached its rename with a writable section on the file, which mapped it at the rename: %v; its open did not deny the section", mapped)
		}
		if !errors.Is(err, windows.ERROR_SHARING_VIOLATION) {
			t.Errorf("a section made writable before the write: %v, and want ERROR_SHARING_VIOLATION, the try's open denied", err)
		}
		holds(t, path, "old")
		alone(t, dir, "app.toml")
	})
	t.Run("mapped at the rename", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		path := filepath.Join(dir, "app.toml")
		put0(t, path, "old")
		var mapped error
		tried := false
		err := File(path, []byte("new"), IfHolds(sha256.Sum256([]byte("old"))), stepWith(func(at string) {
			if at == "renaming" && !tried {
				tried = true
				var view []byte
				if view, _, mapped = viewOf(t, path); mapped == nil {
					view[0] = 'X'
				}
			}
		}))
		if !tried {
			t.Fatal("the write never reached the step \"renaming\"")
		}
		t.Logf("native: a view mapped writable at the rename: %v; the write answered %v", mapped, err)
		if !errors.Is(mapped, windows.ERROR_SHARING_VIOLATION) {
			t.Errorf("a view mapped writable between a try's look and its rename: %v, and want ERROR_SHARING_VIOLATION, as the try holds the file", mapped)
		}
		if err != nil {
			t.Errorf("the write answered %v, and want nil: the bytes it hashed are the ones it replaced", err)
		}
		holds(t, path, "new")
		alone(t, dir, "app.toml")
	})
}

// sectionOf opens path to read and write, sharing all, makes a section on it for read and write,
// and closes the file's handle, as a program that maps the file later does, and answers the section
// handle with its close, which closes it once however often it is called, so a later call never
// closes a handle value the system has given out since, or the error that refused it.
func sectionOf(t *testing.T, path string) (windows.Handle, func(), error) {
	t.Helper()
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return 0, nil, err
	}
	h, err := windows.CreateFile(p, windows.GENERIC_READ|windows.GENERIC_WRITE,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, nil, windows.OPEN_EXISTING, 0, 0)
	if err != nil {
		return 0, nil, err
	}
	m, err := windows.CreateFileMapping(h, nil, windows.PAGE_READWRITE, 0, 0, nil)
	_ = windows.CloseHandle(h)
	if err != nil {
		return 0, nil, err
	}
	var once sync.Once
	drop := func() { once.Do(func() { _ = windows.CloseHandle(m) }) }
	t.Cleanup(drop)
	return m, drop, nil
}

// mapOf maps the first byte of the section m for write and answers the view with its unmap, which
// unmaps once however often it is called, so a later call never unmaps an address another mapping
// has taken since, or the error that refused the map.
func mapOf(t *testing.T, m windows.Handle) ([]byte, func(), error) {
	t.Helper()
	at, err := windows.MapViewOfFile(m, windows.FILE_MAP_WRITE, 0, 0, 1)
	if err != nil {
		return nil, nil, err
	}
	var once sync.Once
	unmap := func() { once.Do(func() { _ = windows.UnmapViewOfFile(at) }) }
	t.Cleanup(unmap)
	return unsafe.Slice((*byte)(unsafe.Add(nil, at)), 1), unmap, nil //nolint:gosec // G103: the view MapViewOfFile answered, one byte of it, unmapped once
}

// viewOf maps the first byte of path for write, as sectionOf and mapOf do, and closes the section's
// handle as well, as mappedView does, so only the view is left, and answers the view with its unmap,
// or the error that refused the map.
func viewOf(t *testing.T, path string) ([]byte, func(), error) {
	t.Helper()
	m, drop, err := sectionOf(t, path)
	if err != nil {
		return nil, nil, err
	}
	view, unmap, err := mapOf(t, m)
	drop()
	return view, unmap, err
}
