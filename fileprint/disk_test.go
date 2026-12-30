package fileprint

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// write makes the file name in dir with body, its times set an hour back unless at is given, and
// is its path.
func write(t *testing.T, dir, name, body string, at ...time.Time) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	when := time.Now().Add(-time.Hour)
	if len(at) > 0 {
		when = at[0]
	}
	if err := os.Chtimes(path, when, when); err != nil {
		t.Fatal(err)
	}
	return path
}

// later is Begin of paths for a read that began past Settle after now: on Unix a file the test just
// wrote has a change time of now, which no Chtimes sets back, so a read that began now would find
// it not settled, and the test waits on no clock to show it.
func later(paths ...string) Look {
	return begin(system(), time.Now().Add(Settle+time.Second), joined(paths))
}

// settled is a print of paths, as later begins it, which must be settled and unmoved.
func settled(t *testing.T, paths ...string) Print {
	t.Helper()
	p := later(paths...).Take()
	if !p.Settled() {
		t.Fatalf("a print of %q, read past Settle after their times, is not settled", paths)
	}
	if path, moved := p.Moved(); moved {
		t.Fatalf("a print of %q moved at %q though nothing changed", paths, path)
	}
	return p
}

func movedAt(t *testing.T, p Print, want, what string) {
	t.Helper()
	if path, moved := p.Moved(); !moved || path != want {
		t.Errorf("%s: Moved is %q %v, want %q", what, path, moved, want)
	}
}

// A file changed just now may change again within one tick of its file system's clock and keep
// its size and its time: its print is not settled, has moved however the file reads, and Kept
// does not keep a fact read with it.
//
// What it costs when this fails: a file saved twice inside one second, the second time with the
// same size, is read once, and the first save's fact is kept for good.
func TestAFileChangedWithinTheClocksTickIsNotSettled(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	now := time.Now().Truncate(time.Second)
	path := write(t, dir, "config", "one", now)
	p := begin(system(), now, []string{path}).Take()
	if p.Settled() {
		t.Fatal("a print of a file changed at its read's start is settled")
	}
	write(t, dir, "config", "two", now)
	movedAt(t, p, path, "a file rewritten inside its clock's tick, with its size and time")

	var k Kept[string, int]
	reads := 0
	for range 2 {
		if _, err := k.Get("config", func() (int, Print, error) {
			l := Begin(path)
			reads++
			return reads, l.Take(), nil
		}); err != nil {
			t.Fatal(err)
		}
	}
	if reads != 2 {
		t.Errorf("a fact read with a print not settled was kept: %d reads of 2 Gets", reads)
	}
}

// A file removed, and a file made where the read found none, each move the print.
//
// What it costs when this fails: a caller keeps the settings of a file a person deleted, or never
// reads the file a person added where the caller looks for one.
func TestARemovedFileOrOneMadeWhereNoneWasMovesThePrint(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	there := write(t, dir, "there", "one")
	absent := filepath.Join(dir, "absent")
	p := settled(t, there, absent)
	if err := os.Remove(there); err != nil {
		t.Fatal(err)
	}
	movedAt(t, p, there, "a file removed")

	p = settled(t, absent)
	write(t, dir, "absent", "")
	movedAt(t, p, absent, "a file made where none was")
}

// A file renamed over the path, with the size, time and mode of the one it replaces, moves the
// print by its identity: its device and inode on Unix, its volume and index on Windows.
//
// What it costs when this fails: an editor or an installer that saves by a rename over the file,
// keeping its size and setting its time, leaves the old fact kept.
func TestAFileRenamedOverThePathWithItsSizeAndTimeMovesThePrint(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	at := time.Now().Add(-time.Hour)
	path := write(t, dir, "config", "one", at)
	p := settled(t, path)
	next := write(t, dir, "next", "two", at)
	if err := os.Rename(next, path); err != nil {
		t.Fatal(err)
	}
	movedAt(t, p, path, "a file renamed over the path with its size and time")
}

// A file removed during the read, an hour-old one whose Take finds its path empty, is not settled:
// Begin found it there.
//
// What it costs when this fails: a marker or a lock file removed as the work it marks ends leaves
// the fact read from it kept, with no time to settle by, for as long as the path stays empty.
func TestAFileRemovedDuringTheReadIsNotSettled(t *testing.T) {
	t.Parallel()
	path := write(t, t.TempDir(), "marker", "in progress")
	l := later(path)
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	p := l.Take()
	if p.Settled() {
		t.Error("a print of a file removed during the read is settled")
	}
	movedAt(t, p, path, "a file removed during the read")
}

// A folder renamed away during the read, with another renamed in at its name, is not settled: the
// file under it at Take is another file, whose size and times may match and whose identity does not.
//
// What it costs when this fails: a release folder swapped in during the read leaves the old
// folder's fact kept under the new folder's file, which nobody touched, and Moved answers false
// while the path reads otherwise.
func TestAFolderSwappedAboveTheFileDuringTheReadIsNotSettled(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	at := time.Now().Add(-time.Hour)
	for _, name := range []string{"current", "next"} {
		if err := os.Mkdir(filepath.Join(dir, name), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	path := write(t, filepath.Join(dir, "current"), "conf", "from one", at)
	write(t, filepath.Join(dir, "next"), "conf", "from two", at)
	l := later(path)
	if err := os.Rename(filepath.Join(dir, "current"), filepath.Join(dir, "gone")); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(dir, "next"), filepath.Join(dir, "current")); err != nil {
		t.Fatal(err)
	}
	p := l.Take()
	if p.Settled() {
		t.Error("a print of a file whose folder was swapped during the read is settled")
	}
	movedAt(t, p, path, "a folder swapped above the file during the read")
}
