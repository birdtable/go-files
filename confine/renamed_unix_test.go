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

// The system's own rename of a file, or of a link, to a second name of it, as it is asked where that
// name is made between the look and the move of RenameNoReplace or RenameEntry, refuses it with
// EEXIST. On macOS, in the entry's own folder where that ignores case, it may answer nil in place of
// EEXIST, and so it may to the entry's own name in another case. Either way the entry keeps a name
// and is what it was, and no other entry changes.
//
// What it costs when this fails: an entry loses its last name, a file its bytes with it, to a process
// that gives it another name at the wrong moment.
func TestTheSystemsRenameToTheFilesOwnSecondNameLeavesItAName(t *testing.T) {
	t.Parallel()
	for _, kind := range []string{"file", "link"} {
		for _, to := range []string{"b.txt", filepath.Join("d", "b.txt")} {
			toSecondName(t, kind, to)
		}
	}
	caseAlone(t, func(dir string) error {
		return renameAt(unix.AT_FDCWD, filepath.Join(dir, "a"), unix.AT_FDCWD, filepath.Join(dir, "A"), false)
	})
}

// toSecondName asks the system's rename for a.txt, of the kind given, to a second name of it at to.
// Where the system makes no second name of a link, it says so in the log and holds nothing.
func toSecondName(t *testing.T, kind, to string) {
	t.Helper()
	dir := t.TempDir()
	at := func(name string) string { return filepath.Join(dir, name) }
	must(t, os.Mkdir(at("d"), 0o755))
	must(t, os.WriteFile(at("other.txt"), []byte("other\n"), 0o644))
	plantKind(t, kind, at("a.txt"))
	was := whatItIs(at("a.txt"))
	_, err := os.Lstat(at("A.TXT"))
	folds := err == nil
	err = unix.Linkat(unix.AT_FDCWD, at("a.txt"), unix.AT_FDCWD, at(to), 0) // 0: a link is not followed
	if kind == "link" && (err != nil || !ownName(at("a.txt"), at(to))) {
		t.Logf("the system made no second name %s of the link: %v", to, err)
		return
	}
	must(t, err)
	err = renameAt(unix.AT_FDCWD, at("a.txt"), unix.AT_FDCWD, at(to), false)
	gap := folds && to == "b.txt"
	if !errors.Is(err, unix.EEXIST) && (!gap || err != nil) {
		t.Errorf("a %s to its second name %s: %v, want EEXIST", kind, to, err)
	}
	var names []string
	for _, name := range []string{"a.txt", to} {
		if whatItIs(at(name)) == was {
			names = append(names, name)
		}
	}
	t.Logf("a %s to its second name %s, the folder ignoring case %t, answered %v and left it at %q", kind, to, folds, err, names)
	if len(names) == 0 || err != nil && len(names) != 2 {
		t.Errorf("a %s to its second name %s answered %v and left it at %q", kind, to, err, names)
	}
	holds(t, dir, "other.txt", "other\n")
}
