package journal

import (
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"testing"

	"github.com/birdtable/go-files/confine"
)

// folderSteps are the steps that write a file in a folder: a Replace that makes one, a Replace
// of one there, an Append that makes one, and a Remove.
func folderSteps() []struct {
	what string
	op   func(*Change) error
} {
	return []struct {
		what string
		op   func(*Change) error
	}{
		{"Replace of a new file", func(c *Change) error { return c.Replace("a/new", []byte("new")) }},
		{"Replace", func(c *Change) error { return c.Replace("a/f", []byte("new")) }},
		{"Append of a new file", func(c *Change) error { return c.Append("a/new", []byte("new")) }},
		{"Remove", func(c *Change) error { return c.Remove("a/f") }},
	}
}

// What it costs when this fails: a step writes or removes a file in a folder its read never went
// through, one the caller never named.
func TestAStepWritesNowhereButTheFolderItRead(t *testing.T) {
	t.Parallel()
	for _, s := range folderSteps() {
		t.Run(s.what, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t)
			f.folders()
			f.j.boundary = func(at string) {
				if at == "before write" {
					f.move()
				}
			}
			ch, err := f.j.Begin("r1", f.root, nil)
			must(t, err)
			is(t, s.what, s.op(ch), confine.ErrOutside)
			f.j.boundary = nil
			f.holds("b", map[string]string{"f": "f"})
			f.holds("a2", map[string]string{"f": "f"})
			f.back()
			must(t, ch.RollBack())
			f.holds("a", map[string]string{"f": "f"})
			f.holds("b", map[string]string{"f": "f"})
		})
	}
}

// folders makes the folders a and b, each holding f with the same bytes.
func (f *fixture) folders() {
	f.t.Helper()
	for _, d := range []string{"a", "b"} {
		must(f.t, f.root.Mkdir(d, 0o700))
		must(f.t, f.root.WriteFile(path.Join(d, "f"), []byte("f"), 0o600))
	}
}

// move moves the folder a to a2, and puts a link to b at a.
func (f *fixture) move() {
	f.t.Helper()
	must(f.t, f.root.Rename("a", "a2"))
	must(f.t, os.Symlink("b", filepath.Join(f.rootPath, "a")))
}

// back takes move back.
func (f *fixture) back() {
	f.t.Helper()
	must(f.t, f.root.Remove("a"))
	must(f.t, f.root.Rename("a2", "a"))
}

// holds fails the test unless the folder dir holds these files, and no more.
func (f *fixture) holds(dir string, files map[string]string) {
	f.t.Helper()
	es, err := fs.ReadDir(f.root.FS(), dir)
	must(f.t, err)
	got := map[string]string{}
	for _, e := range es {
		b, err := f.root.ReadFile(filepath.Join(dir, e.Name()))
		must(f.t, err)
		got[e.Name()] = string(b)
	}
	if !maps.Equal(got, files) {
		f.t.Errorf("%s holds %q, and want %q", dir, got, files)
	}
}
