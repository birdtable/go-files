//go:build unix

package fileprint

import (
	"os"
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

// On Unix a file put in place during the read, with an old modification time set as rsync -t,
// tar, cp -p and touch -r set it, is not settled: its change time is the read's.
//
// What it costs when this fails: the read takes the old file, the print takes the new one with its
// old time and settles, and Kept keeps the old fact until the file next changes.
func TestAFileReplacedDuringTheReadWithAnOldTimeIsNotSettledOnUnix(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	at := time.Now().Add(-time.Hour)
	path := write(t, dir, "config", "one", at)
	began := time.Now()
	if err := os.Rename(write(t, dir, "next", "two", at), path); err != nil {
		t.Fatal(err)
	}
	p := Take(began, path)
	if p.Settled() {
		t.Error("a print of a file put in place during the read with an hour-old time is settled")
	}
	movedAt(t, p, path, "a file put in place during the read with an hour-old time")
}
