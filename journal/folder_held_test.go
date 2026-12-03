package journal

import (
	"os"
	"testing"

	"github.com/birdtable/go-files/confine"
	"github.com/birdtable/go-files/write"
)

// What it costs when this fails: a step's write goes by name after its last look, so a folder
// moved after that look sends the write to wherever the name leads.
func TestAStepWritesInTheFolderItHolds(t *testing.T) {
	t.Parallel()
	after := map[string]map[string]string{
		"Replace of a new file": {"f": "f", "new": "new"},
		"Replace":               {"f": "new"},
		"Append of a new file":  {"f": "f", "new": "new"},
		"Remove":                {},
	}
	for _, s := range folderSteps() {
		t.Run(s.what, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t)
			f.folders()
			f.j.boundary = func(at string) {
				if at == "folder checked" {
					f.move()
				}
			}
			ch, err := f.j.Begin("r1", f.root, nil)
			must(t, err)
			is(t, s.what, s.op(ch), confine.ErrOutside)
			f.j.boundary = nil
			f.holds("b", map[string]string{"f": "f"})
			f.holds("a2", after[s.what])
			f.back()
			must(t, ch.RollBack())
			f.holds("a", map[string]string{"f": "f"})
			f.holds("b", map[string]string{"f": "f"})
		})
	}
}

// What it costs when this fails: a step reads or writes through a link in its folders.
func TestAStepThroughALinkIsRefused(t *testing.T) {
	t.Parallel()
	for _, s := range folderSteps() {
		t.Run(s.what, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t)
			f.folders()
			f.move()
			ch, err := f.j.Begin("r1", f.root, nil)
			must(t, err)
			is(t, s.what, s.op(ch), confine.ErrOutside)
			must(t, ch.RollBack())
			f.holds("b", map[string]string{"f": "f"})
			f.holds("a2", map[string]string{"f": "f"})
		})
	}
}

// What it costs when this fails: on a system that cannot walk a path with no link followed, a
// step writes in a folder by name, where any link may lead it.
func TestAStepIsRefusedWhereNoFolderCanBeWalked(t *testing.T) {
	t.Parallel()
	for _, s := range folderSteps() {
		t.Run(s.what, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t)
			f.folders()
			f.j.walk = &os.PathError{Op: "walk", Path: "a", Err: write.ErrNoFileIndex}
			ch, err := f.j.Begin("r1", f.root, nil)
			must(t, err)
			err = s.op(ch)
			is(t, s.what, err, confine.ErrOutside)
			is(t, s.what, err, write.ErrNoFileIndex)
			must(t, ch.RollBack())
			f.holds("a", map[string]string{"f": "f"})
		})
	}
	f := newFixture(t)
	f.j.walk = &os.PathError{Op: "walk", Path: "a", Err: write.ErrNoFileIndex}
	ch, err := f.j.Begin("r1", f.root, nil)
	must(t, err)
	must(t, ch.Replace("c", []byte("c new")))
	must(t, ch.Done())
	b, err := f.root.ReadFile("c")
	if err != nil || string(b) != "c new" {
		t.Errorf("a file in the root itself holds %q, %v, and want c new: it has no folder to walk", b, err)
	}
}

// What it costs when this fails: a roll back puts a file back, or removes one, in a folder its
// read never went through, one the run never named.
func TestARollBackPutsBackOnlyInTheFolderItRead(t *testing.T) {
	t.Parallel()
	for _, s := range []struct {
		what string
		op   func(*Change) error
		a2   map[string]string
	}{
		{"Remove", func(c *Change) error { return c.Remove("a/g") }, map[string]string{"f": "f"}},
		{"Replace", func(c *Change) error { return c.Replace("a/f", []byte("new")) }, map[string]string{"f": "new", "g": "g"}},
	} {
		t.Run(s.what, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t)
			f.folders()
			must(t, f.root.WriteFile("a/g", []byte("g"), 0o600))
			ch, err := f.j.Begin("r1", f.root, nil)
			must(t, err)
			must(t, s.op(ch))
			f.j.boundary = func(at string) {
				if at == "before put-back" {
					must(t, f.root.WriteFile("b/f", []byte("new"), 0o600))
					f.move()
				}
			}
			is(t, s.what, ch.RollBack(), confine.ErrOutside)
			f.j.boundary = nil
			f.holds("b", map[string]string{"f": "new"})
			f.holds("a2", s.a2)
			f.back()
			must(t, f.j.Recover(f.root))
			f.holds("a", map[string]string{"f": "f", "g": "g"})
			f.holds("b", map[string]string{"f": "new"})
		})
	}
}
