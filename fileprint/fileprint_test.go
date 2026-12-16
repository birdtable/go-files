package fileprint

import (
	"errors"
	"io/fs"
	"slices"
	"testing"
	"time"
)

// A print has moved once any path it holds reads otherwise: a file's size, time or mode changed,
// a file gone, one there where none was, or a stat that now fails. A print from a file changed
// within Settle of its read, or with a stat that failed, is not settled and has moved however it
// reads.
//
// What it costs when this fails: a caller keeps a config or a fact past a person's edit, and acts
// on settings no file holds.
func TestAPrintMovesWhenAnyPathItHoldsReadsOtherwise(t *testing.T) {
	t.Parallel()
	old := time.Now().Add(-time.Hour)
	fresh := func() *files {
		return &files{by: map[string]info{"a": {size: 1, mod: old}, "b": {size: 2, mod: old, mode: 0o600}}}
	}
	for _, c := range []struct {
		what   string
		change func(*files)
		moved  string
	}{
		{"nothing", func(*files) {}, ""},
		{"a's size", func(f *files) { f.set("a", info{size: 9, mod: old}) }, "a"},
		{"b's time", func(f *files) { f.set("b", info{size: 2, mod: old.Add(time.Second), mode: 0o600}) }, "b"},
		{"b's mode", func(f *files) { f.set("b", info{size: 2, mod: old, mode: 0o644}) }, "b"},
		{"a gone", func(f *files) { f.drop("a") }, "a"},
		{"c there", func(f *files) { f.set("c", info{mod: old}) }, "c"},
		{"c's stat refused where c was not", func(f *files) { f.failWith("c", fs.ErrPermission) }, "c"},
	} {
		f := fresh()
		p := f.take(time.Now(), "a", "b", "c")
		if !p.Settled() {
			t.Fatalf("%s: a print of hour-old files is not settled", c.what)
		}
		c.change(f)
		path, moved := p.Moved()
		if moved != (c.moved != "") || path != c.moved {
			t.Errorf("%s: Moved is %q %v, want %q", c.what, path, moved, c.moved)
		}
	}

	for _, c := range []struct {
		what   string
		change func(*files)
	}{
		{"b changed a moment ago", func(f *files) { f.set("b", info{size: 2, mod: time.Now()}) }},
		{"b's stat refused", func(f *files) { f.failWith("b", errors.New("refused")) }},
	} {
		f := fresh()
		c.change(f)
		p := f.take(time.Now(), "a", "b")
		if p.Settled() {
			t.Errorf("%s: the print is settled", c.what)
		}
		if path, moved := p.Moved(); !moved || path != "b" {
			t.Errorf("%s: Moved is %q %v, want b", c.what, path, moved)
		}
	}
	if _, moved := (Print{}).Moved(); !moved {
		t.Error("the zero print has not moved")
	}
	if (Print{}).Settled() {
		t.Error("the zero print is settled")
	}
	if got := fresh().take(time.Now(), "b", "a", "c").Paths(); !slices.Equal(got, []string{"b", "a", "c"}) {
		t.Errorf("Paths is %q, want b a c", got)
	}
}

// Kept reads a fact once and hands it back while its print stands, reads it again once the print
// moves, and keeps nothing read with a print not settled or by a read that failed; its counts say
// which Gets read.
//
// What it costs when this fails: a caller reads every file, or starts a process, on every pass
// though nothing moved; or it keeps a fact past the change that should have dropped it.
func TestKeptReadsAgainOnlyWhenThePrintMoves(t *testing.T) {
	t.Parallel()
	old := time.Now().Add(-time.Hour)
	f := &files{by: map[string]info{"config": {size: 1, mod: old}}}
	var k Kept[string, int]
	reads := 0
	var fail error
	read := func() (int, Print, error) {
		reads++
		return reads, f.take(time.Now(), "config"), fail
	}
	// gets is n Gets' facts in turn.
	gets := func(n int) []int {
		t.Helper()
		out := make([]int, n)
		for i := range out {
			v, err := k.Get("clone", read)
			if err != nil {
				t.Fatal(err)
			}
			out[i] = v
		}
		return out
	}
	if !slices.Equal(gets(3), []int{1, 1, 1}) {
		t.Fatalf("an unmoved fact was read again: %d reads", reads)
	}
	if hits, misses := k.Counts(); hits != 2 || misses != 1 {
		t.Errorf("counts %d hits %d misses, want 2 and 1", hits, misses)
	}

	f.set("config", info{size: 2, mod: old})
	if !slices.Equal(gets(2), []int{2, 2}) {
		t.Fatalf("a moved fact was not read again once: %d reads", reads)
	}

	f.set("config", info{size: 3, mod: time.Now()})
	if !slices.Equal(gets(2), []int{3, 4}) {
		t.Fatalf("a fact from a print not settled was kept: %d reads", reads)
	}

	f.set("config", info{size: 3, mod: old})
	fail = errors.New("unread")
	if _, err := k.Get("clone", read); err == nil {
		t.Fatal("a failed read's error was not handed back")
	}
	fail = nil
	if !slices.Equal(gets(2), []int{6, 6}) {
		t.Fatalf("a failed read was kept: %d reads", reads)
	}
	if hits, misses := k.Counts(); hits != 4 || misses != 6 {
		t.Errorf("counts %d hits %d misses, want 4 and 6", hits, misses)
	}
}

// A path that reads otherwise at Take than at Begin is not settled, whatever its time: a file
// removed or made during the read, or changed during it with a time from a clock behind this
// host's by more than Settle, as an NFS or SMB server's may be.
//
// What it costs when this fails: the fact read from a file that changed or went during the read is
// kept as fresh, and every later Get answers it with no read while the path stays as Take found it.
func TestAPathThatReadsOtherwiseAtTakeThanAtBeginIsNotSettled(t *testing.T) {
	t.Parallel()
	old := time.Now().Add(-time.Hour)
	for _, c := range []struct {
		what    string
		change  func(f *files, began time.Time)
		settled bool
	}{
		{"nothing", func(*files, time.Time) {}, true},
		{"config removed", func(f *files, _ time.Time) { f.drop("config") }, false},
		{"absent made", func(f *files, _ time.Time) { f.set("absent", info{mod: old}) }, false},
		{"config written, its time from a clock ten minutes behind", func(f *files, began time.Time) {
			f.set("config", info{size: 2, mod: began.Add(-10 * time.Minute)})
		}, false},
	} {
		f := &files{by: map[string]info{"config": {size: 1, mod: old}}}
		began := time.Now()
		l := f.begin(began, "config", "absent")
		c.change(f, began)
		p := l.Take()
		if p.Settled() != c.settled {
			t.Errorf("%s during the read: Settled is %v, want %v", c.what, p.Settled(), c.settled)
		}
		if _, moved := p.Moved(); moved == c.settled {
			t.Errorf("%s during the read: Moved is %v", c.what, moved)
		}
	}
	if p := (Look{}).Take(); p.Settled() || p.by != nil {
		t.Error("the zero Look's Take is not the zero Print")
	}
}

// Kept keeps no fact read from a file that was removed during the read: the print's Take finds
// the path empty, which has no time to settle by, and Begin found it there.
//
// What it costs when this fails: a marker or a lock file that ends with the work it marks leaves
// its fact kept, and every later Get answers "in progress" with no read for as long as the path
// stays empty.
func TestKeptKeepsNoFactReadFromAFileRemovedDuringTheRead(t *testing.T) {
	t.Parallel()
	f := &files{by: map[string]info{"marker": {size: 1, mod: time.Now().Add(-time.Hour)}}}
	var k Kept[string, string]
	reads := 0
	read := func() (string, Print, error) {
		reads++
		l := f.begin(time.Now(), "marker")
		got := "absent"
		if reads == 1 {
			got = "in progress"
			f.drop("marker")
		}
		return got, l.Take(), nil
	}
	for _, want := range []string{"in progress", "absent", "absent"} {
		got, err := k.Get("marker", read)
		if err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Fatalf("Get is %q, want %q: the fact read from a file removed during the read was kept", got, want)
		}
	}
	if hits, misses := k.Counts(); hits != 1 || misses != 2 {
		t.Errorf("counts %d hits %d misses, want 1 and 2", hits, misses)
	}
}
