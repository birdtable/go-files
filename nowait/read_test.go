package nowait_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/birdtable/go-files/nowait"
)

// Read answers a file of exactly the cap whole, refuses one byte over it with ErrOverCap and none
// of its bytes, answers an empty file at a cap of 0, and refuses a cap below zero, matching
// fs.ErrInvalid; each refusal is an *fs.PathError naming the path.
//
// What it costs when this fails: a file of the cap is refused, or one past it is answered cut to
// the cap, so a caller takes the first bytes of a longer file for the whole of it, or a negative cap
// reads as no cap.
func TestReadAnswersAFileOfTheCapAndRefusesOneByteOver(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	file := filepath.Join(dir, "file")
	if err := os.WriteFile(file, []byte("held"), 0o600); err != nil {
		t.Fatal(err)
	}
	empty := filepath.Join(dir, "empty")
	if err := os.WriteFile(empty, nil, 0o600); err != nil {
		t.Fatal(err)
	}

	if got, err := nowait.Read(file, 4); err != nil || string(got) != "held" {
		t.Errorf("Read of 4 bytes at a cap of 4: %q, %v, and want %q", got, err, "held")
	}
	if got, err := nowait.Read(file, 1<<20); err != nil || string(got) != "held" {
		t.Errorf("Read of 4 bytes at a cap of 1 MiB: %q, %v, and want %q", got, err, "held")
	}
	if got, err := nowait.Read(empty, 0); err != nil || got == nil || len(got) != 0 {
		t.Errorf("Read of an empty file at a cap of 0: %q (nil %v), %v, and want no bytes and no error", got, got == nil, err)
	}
	for _, c := range []struct {
		limit int64
		want  error
	}{
		{3, nowait.ErrOverCap},
		{0, nowait.ErrOverCap},
		{-1, fs.ErrInvalid},
	} {
		got, err := nowait.Read(file, c.limit)
		pe, ok := errors.AsType[*fs.PathError](err)
		if got != nil || !errors.Is(err, c.want) || !ok || pe.Path != file {
			t.Errorf("Read of 4 bytes at a cap of %d: %q, %v, and want nothing and an *fs.PathError on %q matching %v", c.limit, got, err, file, c.want)
		}
	}
}

// Read refuses a folder with ErrNotRegular, by the handle it opened, and reads nothing.
//
// What it costs when this fails: a folder swapped in at a config's name is answered as a file's
// bytes, or fails in a way a caller cannot tell from a missing file.
func TestReadRefusesAFolder(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	got, err := nowait.Read(dir, 64)
	pe, ok := errors.AsType[*fs.PathError](err)
	if got != nil || !errors.Is(err, nowait.ErrNotRegular) || !ok || pe.Op != "read" || pe.Path != dir {
		t.Errorf("Read of a folder: %q, %v, and want nothing and an *fs.PathError of op read on %q matching ErrNotRegular", got, err, dir)
	}
}

// Read takes a clean absolute path alone, as Open does: a relative path, or one filepath.Clean would
// change, is refused matching fs.ErrInvalid, and nothing is read.
//
// What it costs when this fails: a relative name is read against whatever folder the process is
// in, and an unclean one names through a ".." a file the caller never named.
func TestReadTakesACleanAbsolutePathOnly(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	sep := string(filepath.Separator)
	if err := os.Mkdir(filepath.Join(dir, "sub"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "file"), []byte("held"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{
		"file", "." + sep + "file", "",
		dir + sep + "sub" + sep + ".." + sep + "file",
		dir + sep + "." + sep + "file",
		dir + sep + sep + "file",
	} {
		got, err := nowait.Read(p, 64)
		if got != nil || !errors.Is(err, fs.ErrInvalid) {
			t.Errorf("Read(%q): %q, %v, and want nothing and a refusal matching fs.ErrInvalid", p, got, err)
		}
	}
}
