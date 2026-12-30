package fileprint

import (
	"io/fs"
	"testing"
	"time"
)

// unchanged fails the test where p has changed.
func unchanged(t *testing.T, p Print, what string) {
	t.Helper()
	if path, changed := p.Changed(); changed {
		t.Errorf("%s: Changed is %q true, want false", what, path)
	}
}

// A file changed a moment before the read has moved and has not changed, until it changes again.
//
// What it costs when this fails: a watch begun on a file just saved fires at once and at every look
// after, with nothing changed, for as long as it keeps the print.
func TestAFileChangedJustBeforeTheReadHasMovedAndNotChanged(t *testing.T) {
	t.Parallel()
	now := time.Now()
	f := &files{by: map[string]info{"config": {size: 1, mod: now}}}
	p := f.take(now, "config")
	movedAt(t, p, "config", "a file changed a moment before the read")
	unchanged(t, p, "a file changed a moment before the read")
	f.set("config", info{size: 2, mod: now.Add(time.Second)})
	changedAt(t, p, "config", "the file changed again")
}

// A file swapped during the read has changed, though it reads now as Take found it: the fact may be
// the old file's. The first such path in the print's order is the one named.
//
// What it costs when this fails: a watch holds the new file as its baseline and the old file's fact,
// and never fires.
func TestAFileSwappedDuringTheReadHasChanged(t *testing.T) {
	t.Parallel()
	old := time.Now().Add(-time.Hour)
	f := &files{by: map[string]info{"a": {size: 1, mod: old}, "b": {size: 1, mod: old}, "c": {size: 1, mod: old}}}
	l := f.begin(time.Now(), "a", "b", "c")
	f.set("b", info{size: 1, mod: old.Add(-time.Hour)})
	p := l.Take()
	changedAt(t, p, "b", "a file swapped during the read")
	f.drop("c")
	changedAt(t, p, "b", "a file swapped during the read, and one after it gone since")
	f.drop("a")
	changedAt(t, p, "a", "a file swapped during the read, and one before it gone since")
}

// A path has changed once its file does, or a file is made where none was, or its stat begins or
// stops failing; one whose stat failed at both looks and still fails has not. The zero Print has
// changed, and so has a print written as moved and read back.
//
// What it costs when this fails: a watch on a path this account may not read fires at every look; or
// one misses the file it waits for being made, or its folder being opened to it.
func TestAPrintChangesOnceAPathReadsOtherwise(t *testing.T) {
	t.Parallel()
	old := time.Now().Add(-time.Hour)
	for _, c := range []struct {
		what    string
		change  func(*files)
		changed string
	}{
		{"nothing", func(*files) {}, ""},
		{"there's size", func(f *files) { f.set("there", info{size: 2, mod: old}) }, "there"},
		{"there gone", func(f *files) { f.drop("there") }, "there"},
		{"absent made", func(f *files) { f.set("absent", info{mod: old}) }, "absent"},
		{"there's stat refused", func(f *files) { f.failWith("there", fs.ErrPermission) }, "there"},
		{"refused's stat answers", func(f *files) { f.failWith("refused", nil) }, "refused"},
	} {
		f := &files{by: map[string]info{"there": {size: 1, mod: old}}}
		f.failWith("refused", fs.ErrPermission)
		p := f.take(time.Now(), "there", "absent", "refused")
		unchanged(t, p, c.what+", before it")
		c.change(f)
		if c.changed == "" {
			unchanged(t, p, c.what)
			continue
		}
		changedAt(t, p, c.changed, c.what)
	}

	changedAt(t, Print{}, "", "the zero Print")
	b, err := Print{}.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	back, err := DecodePrint(b)
	if err != nil {
		t.Fatal(err)
	}
	changedAt(t, back, "", "a print written as moved, read back")
}
