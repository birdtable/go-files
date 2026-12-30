//go:build unix

package fileprint

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

// On Unix a file written in place, with its size kept and its time set back, moves the print by
// its change time, which no program can set back.
//
// What it costs when this fails: a program that rewrites a file in place and puts its time back,
// as an archive tool or a sync does, leaves the old fact kept.
func TestAFileWrittenInPlaceWithItsTimeSetBackMovesThePrintOnUnix(t *testing.T) {
	t.Parallel()
	at := time.Now().Add(-time.Hour)
	path := write(t, t.TempDir(), "config", "one", at)
	p := settled(t, path)
	took := p.seen[0].id.change
	// A file system's change time may tick coarser than the calls, so the file is written again
	// until its change time differs from the one the print holds, a bounded number of times.
	for i := 0; ; i++ {
		if i == 1_000_000 {
			t.Fatal("the change time never moved in a million rewrites")
		}
		if err := os.WriteFile(path, []byte("two"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(path, at, at); err != nil {
			t.Fatal(err)
		}
		fi, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if fi.Size() != 3 || !fi.ModTime().Equal(p.seen[0].mod) {
			t.Fatalf("the rewrite left size %d and time %v, want 3 and %v", fi.Size(), fi.ModTime(), p.seen[0].mod)
		}
		if !idFrom(fi).change.Equal(took) {
			break
		}
	}
	movedAt(t, p, path, "a file written in place with its size kept and its time set back")
}

// A file renamed over the path moves the print by its device or its inode alone, where its size,
// time, mode and change time read as before.
//
// What it costs when this fails: on a file system whose change time ticks coarser than a save, a
// rename over the file with its size and time kept leaves the old fact kept.
func TestAnotherDeviceOrInodeAloneMovesThePrintOnUnix(t *testing.T) {
	t.Parallel()
	old := time.Now().Add(-time.Hour)
	id := sysID{dev: 1, ino: 2, change: old}
	for _, c := range []struct {
		what string
		id   sysID
	}{
		{"another inode", sysID{dev: 1, ino: 3, change: old}},
		{"another device", sysID{dev: 4, ino: 2, change: old}},
	} {
		f := &files{by: map[string]info{"config": {size: 1, mod: old, id: id}}}
		p := f.take(time.Now(), "config")
		if _, moved := p.Moved(); moved {
			t.Fatalf("%s: the print moved before the rename", c.what)
		}
		f.set("config", info{size: 1, mod: old, id: c.id})
		movedAt(t, p, "config", c.what)
	}
}

// On Unix a file put in place just before the read, with an old modification time set as rsync -t,
// tar, cp -p and touch -r set it, is not settled: its change time is within Settle of the read's
// start, though it reads the same at Begin and at Take.
//
// What it costs when this fails: a second put in place inside the change time's tick, with the
// size and the old time kept, is never seen, and Kept keeps the first file's fact until the file
// next changes.
func TestAFileReplacedJustBeforeTheReadWithAnOldTimeIsNotSettledOnUnix(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	at := time.Now().Add(-time.Hour)
	path := write(t, dir, "config", "one", at)
	if err := os.Rename(write(t, dir, "next", "two", at), path); err != nil {
		t.Fatal(err)
	}
	p := Begin(path).Take()
	if p.Settled() {
		t.Error("a print of a file put in place just before the read with an hour-old time is settled")
	}
	movedAt(t, p, path, "a file put in place just before the read with an hour-old time")
}

// On Unix a file read through a link that is turned to another folder during the read is not
// settled: the file at Take is another file, whose size and times may match and whose device and
// inode do not.
//
// What it costs when this fails: a deploy that turns its "current" link during the read leaves the
// old release's fact kept under the new release's file, and Moved answers false while the path
// reads otherwise.
func TestALinkTurnedAboveTheFileDuringTheReadIsNotSettledOnUnix(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	at := time.Now().Add(-time.Hour)
	for _, name := range []string{"one", "two"} {
		if err := os.Mkdir(filepath.Join(dir, name), 0o700); err != nil {
			t.Fatal(err)
		}
		write(t, filepath.Join(dir, name), "conf", "from "+name, at)
	}
	current := filepath.Join(dir, "current")
	if err := os.Symlink("one", current); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(current, "conf")
	l := later(path)
	turned := filepath.Join(dir, "turned")
	if err := os.Symlink("two", turned); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(turned, current); err != nil {
		t.Fatal(err)
	}
	p := l.Take()
	if p.Settled() {
		t.Error("a print of a file whose link was turned during the read is settled")
	}
	movedAt(t, p, path, "a link turned above the file during the read")
}

// Add joins a relative path to the working folder as it is at Add, with its links followed and
// nothing cleaned, as Begin joins one.
//
// What it costs when this fails: a read that works in another folder than it began in, or whose
// process moves on after it, has a print of another file than the one it read.
func TestAddJoinsARelativePathToTheWorkingFolderAtAddOnUnix(t *testing.T) {
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	l := Begin()
	t.Chdir(dir)
	l.Add("l/../x")
	t.Chdir(t.TempDir())
	p := l.Take()
	if got, want := p.Paths(), []string{dir + "/l/../x"}; !slices.Equal(got, want) {
		t.Fatalf("Add(\"l/../x\") in %s holds %q, want %q", dir, got, want)
	}
}
