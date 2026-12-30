package fileprint

import (
	"errors"
	"os"
	"slices"
	"strconv"
	"testing"
	"time"
)

// notKept fails the test where Kept hands back, at a second Get, a fact read with p.
func notKept(t *testing.T, p Print, what string) {
	t.Helper()
	var k Kept[string, int]
	reads := 0
	for range 2 {
		if _, err := k.Get("fact", func() (int, Print, error) { reads++; return reads, p, nil }); err != nil {
			t.Fatal(err)
		}
	}
	if reads != 2 {
		t.Errorf("%s: the fact was kept: %d reads of 2 Gets", what, reads)
	}
}

// changedAt fails the test where p has not changed at want.
func changedAt(t *testing.T, p Print, want, what string) {
	t.Helper()
	if path, changed := p.Changed(); !changed || path != want {
		t.Errorf("%s: Changed is %q %v, want %q true", what, path, changed, want)
	}
}

// A file found during the read and added before it was opened, then swapped for one of its size with
// another old time, is not settled: Add looked at it before the swap. The file system here gives no
// change time, as Windows gives none, so nothing but Add's own look can say it.
//
// What it costs when this fails: a read that follows an include keeps the old file's fact under the
// new file's print, and nothing reads it again until the new file changes.
func TestAFileSwappedAfterAddAndBeforeTakeIsNotSettled(t *testing.T) {
	t.Parallel()
	path := absolute("include")
	old := time.Now().Add(-time.Hour)
	f := &files{by: map[string]info{path: {size: 3, mod: old}}}
	l := f.begin(time.Now())
	l.Add(path)
	f.set(path, info{size: 3, mod: old.Add(-time.Hour)})
	p := l.Take()
	if p.Settled() {
		t.Error("a print of a file swapped after Add is settled")
	}
	movedAt(t, p, path, "a file swapped after Add")
	changedAt(t, p, path, "a file swapped after Add")
	notKept(t, p, "a file swapped after Add")
}

// A file added as the read found it, on a real disk, and removed before Take is not settled, though
// Take finds no file there and so no time to settle by.
//
// What it costs when this fails: a marker the read found and that went as the read ended leaves its
// fact kept for as long as the path stays empty.
func TestAFileRemovedAfterAddAndBeforeTakeIsNotSettled(t *testing.T) {
	t.Parallel()
	path := write(t, t.TempDir(), "marker", "in progress")
	l := later()
	l.Add(path)
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	p := l.Take()
	if p.Settled() {
		t.Error("a print of a file removed after Add is settled")
	}
	movedAt(t, p, path, "a file removed after Add")
	changedAt(t, p, path, "a file removed after Add")
	notKept(t, p, "a file removed after Add")
}

// Paths added stand beside Begin's in one print, in the order they were given, and it settles, moves
// and is kept as a print of Begin's paths alone is. Settle counts from Begin, not from Add.
//
// What it costs when this fails: a read that adds its paths is never kept, or a file written while
// the read ran settles because it was added late.
func TestPathsAddedStandBesideBegins(t *testing.T) {
	t.Parallel()
	a, b, c, d := absolute("a"), absolute("b"), absolute("c"), absolute("d")
	now := time.Now()
	old := now.Add(-time.Hour)
	f := &files{by: map[string]info{a: {size: 1, mod: old}, b: {size: 2, mod: old}, d: {size: 4, mod: old}}}
	l := f.begin(now, a)
	l.Add(b, c)
	l.Add()
	l.Add(d)
	p := l.Take()
	if got, want := p.Paths(), []string{a, b, c, d}; !slices.Equal(got, want) {
		t.Fatalf("Paths is %q, want %q", got, want)
	}
	if path, moved := p.Moved(); moved || !p.Settled() {
		t.Fatalf("a print of old files, two added: Settled %v, Moved %q %v", p.Settled(), path, moved)
	}
	f.set(c, info{mod: old})
	movedAt(t, p, c, "a file made at a path added while nothing was there")

	f.set(b, info{size: 2, mod: now.Add(-Settle)})
	young := f.begin(now)
	young.Add(b)
	if young.Take().Settled() {
		t.Error("a print of a file added, its time Settle before Begin, is settled")
	}
}

// A path added twice keeps both its first looks: one swapped between the two is not settled, though
// the second look and Take's read the same, nor is one swapped before the second and put back before
// Take, though the first look and Take's do.
//
// What it costs when this fails: a file two others include, swapped between the two, is read once as
// the old file and once as the new, and the fact made of both is kept.
func TestAPathAddedTwiceKeepsItsFirstLook(t *testing.T) {
	t.Parallel()
	path := absolute("include")
	old := time.Now().Add(-time.Hour)
	for _, c := range []struct {
		what  string
		begin []string
		back  bool
	}{
		{"added twice, swapped between", nil, false},
		{"given to Begin and added, swapped between", []string{path}, false},
		{"added twice, swapped between and put back", nil, true},
	} {
		was := info{size: 3, mod: old}
		f := &files{by: map[string]info{path: was}}
		l := f.begin(time.Now(), c.begin...)
		if c.begin == nil {
			l.Add(path)
		}
		f.set(path, info{size: 3, mod: old.Add(-time.Hour)})
		l.Add(path)
		if c.back {
			f.set(path, was)
		}
		p := l.Take()
		if p.Settled() {
			t.Errorf("a path %s: the print is settled", c.what)
		}
		movedAt(t, p, path, c.what)
		changedAt(t, p, path, c.what)
	}
}

// Add on the zero Look leaves it the zero Look, whose Take is the zero Print, which has moved.
//
// What it costs when this fails: a caller that forgot Begin has a print with no start to settle by,
// and a file changed as it was read is kept.
func TestAddOnTheZeroLookLeavesItZero(t *testing.T) {
	t.Parallel()
	var l Look
	l.Add(absolute("a"))
	p := l.Take()
	if p.by != nil || p.seen != nil || p.Settled() {
		t.Errorf("the zero Look's Take after Add is %+v, want the zero Print", p)
	}
	movedAt(t, p, "", "the zero Look after Add")
	changedAt(t, p, "", "the zero Look after Add")
}

// Two copies of one Look each hold what was added before the copy and what is added to them after,
// and nothing added to the other. The copy is made after each count of Adds from none to seven, since looks
// held in one slice would be shared only where a copy found spare room in it.
//
// What it costs when this fails: a path one copy added takes the place of the other's, whose print
// then does not hold a file its fact was read from, and the fact stands past that file's change.
func TestACopiedLookSharesNoPathAddedAfterTheCopy(t *testing.T) {
	t.Parallel()
	f := &files{by: map[string]info{}}
	for n := range 8 {
		one := f.begin(time.Now(), absolute("begun"))
		both := []string{absolute("begun")}
		for i := range n {
			path := absolute("both" + strconv.Itoa(i))
			one.Add(path)
			both = append(both, path)
		}
		two := one
		one.Add(absolute("one"))
		two.Add(absolute("two"))
		if got, want := one.Take().Paths(), slices.Concat(both, []string{absolute("one")}); !slices.Equal(got, want) {
			t.Errorf("copied after %d Adds, the first holds %q, want %q", n, got, want)
		}
		if got, want := two.Take().Paths(), slices.Concat(both, []string{absolute("two")}); !slices.Equal(got, want) {
			t.Errorf("copied after %d Adds, the second holds %q, want %q", n, got, want)
		}
	}
}

// A print of no path is not settled and has moved at "", so no fact is kept on it, in this process
// or by its bytes; and it has not changed, since nothing it holds can. The bytes an older version
// wrote for one that stood are refused.
//
// What it costs when this fails: a read that was to add the paths it found, and found none or forgot
// to, has its first fact kept for good.
func TestAPrintOfNoPathIsNotSettled(t *testing.T) {
	t.Parallel()
	added := Begin()
	added.Add()
	for _, c := range []struct {
		what string
		p    Print
	}{{"Begin of no path", Begin().Take()}, {"Begin and Add of no path", added.Take()}} {
		if c.p.Settled() {
			t.Errorf("%s: the print is settled", c.what)
		}
		movedAt(t, c.p, "", c.what)
		if path, changed := c.p.Changed(); changed {
			t.Errorf("%s: Changed is %q true, want false", c.what, path)
		}
		notKept(t, c.p, c.what)
		b, err := c.p.MarshalBinary()
		if err != nil {
			t.Fatal(err)
		}
		back, err := DecodePrint(b)
		if err != nil {
			t.Fatalf("%s: DecodePrint of its bytes: %v", c.what, err)
		}
		movedAt(t, back, "", c.what+", read back")
	}
	if _, err := DecodePrint(append(head(formSettled), 0)); !errors.Is(err, ErrEncoding) {
		t.Errorf("DecodePrint of a settled print of no path is %v, and want ErrEncoding", err)
	}
}
