//go:build linux || darwin

package confine

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/unix"
)

// Each answer of the system's rename is the error it means: a name that is there is fs.ErrExist,
// naming the name that is taken; a
// kernel or file system that does not take the flag is ErrNoExchange for a swap and
// errors.ErrUnsupported, not ErrNoExchange, for a move; and any other answer is itself. None is
// ErrOutside. A real file system with no swap, a FAT image, is held by hand (the pull request
// names the run).
//
// What it costs when this fails: a program that falls back from a swap to two renames cannot tell
// that it should, or a taken name reads as a failure to retry.
func TestEachAnswerOfTheRenameIsTheErrorItMeans(t *testing.T) {
	t.Parallel()
	cases := []struct {
		what     string
		errno    unix.Errno
		exchange bool
		want     error
	}{
		{"a name that is there", unix.EEXIST, false, fs.ErrExist},
		{"no swap here", unix.EOPNOTSUPP, true, ErrNoExchange},
		{"no move without replacing here", unix.EOPNOTSUPP, false, errors.ErrUnsupported},
		{"a denial", unix.EACCES, false, fs.ErrPermission},
	}
	for _, c := range cases {
		err := renamed(c.errno, "a", "b", c.exchange)
		if !errors.Is(err, c.want) || errors.Is(err, ErrOutside) {
			t.Errorf("%s: %v, want %v", c.what, err, c.want)
		}
	}
	if len(cases) != 4 {
		t.Fatalf("held %d answers", len(cases))
	}
	if pe, ok := errors.AsType[*fs.PathError](renamed(unix.EEXIST, "a", "b", false)); !ok || pe.Path != "b" {
		t.Errorf("a name that is there: %v, want it to name b, the name that is taken", pe)
	}
	if err := renamed(unix.EOPNOTSUPP, "a", "b", false); errors.Is(err, ErrNoExchange) {
		t.Errorf("a move with no flag: %v matches ErrNoExchange", err)
	}
	if err := renamed(nil, "a", "b", true); err != nil {
		t.Errorf("no error: %v", err)
	}
}

// The system's own rename of a file to its second name, as it is asked where that name is made
// between the look and the move of RenameNoReplace or RenameEntry, refuses it with EEXIST. On macOS, in the file's own
// folder where that ignores case, it may answer nil in place of EEXIST. Either way the file keeps a
// name and its bytes, and no other file changes.
//
// What it costs when this fails: a file loses its last name, and its bytes with it, to a process
// that gives it another name at the wrong moment.
func TestTheSystemsRenameToTheFilesOwnSecondNameLeavesItAName(t *testing.T) {
	t.Parallel()
	for _, to := range []string{"b.txt", filepath.Join("d", "b.txt")} {
		dir := t.TempDir()
		must(t, os.Mkdir(filepath.Join(dir, "d"), 0o755))
		must(t, os.WriteFile(filepath.Join(dir, "other.txt"), []byte("other\n"), 0o644))
		must(t, os.WriteFile(filepath.Join(dir, "a.txt"), []byte("a\n"), 0o644))
		_, err := os.Lstat(filepath.Join(dir, "A.TXT"))
		folds := err == nil
		must(t, os.Link(filepath.Join(dir, "a.txt"), filepath.Join(dir, to)))
		err = renameAt(unix.AT_FDCWD, filepath.Join(dir, "a.txt"), unix.AT_FDCWD, filepath.Join(dir, to), false)
		t.Logf("a.txt to its second name %s, the folder ignoring case %t: %v", to, folds, err)
		gap := folds && to == "b.txt"
		if !errors.Is(err, unix.EEXIST) && (!gap || err != nil) {
			t.Errorf("a.txt to its second name %s: %v, want EEXIST", to, err)
		}
		var names []string
		for _, name := range []string{"a.txt", to} {
			b, rerr := os.ReadFile(filepath.Join(dir, name))
			if rerr == nil && string(b) == "a\n" {
				names = append(names, name)
			}
		}
		t.Logf("a.txt to its second name %s answered %v and left the file at %q", to, err, names)
		if len(names) == 0 || err != nil && len(names) != 2 {
			t.Errorf("a.txt to its second name %s answered %v and left the file at %q", to, err, names)
		}
		holds(t, dir, "other.txt", "other\n")
	}
}
