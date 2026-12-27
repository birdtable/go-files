package journal

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/birdtable/go-files/confine"
)

// forgetStops are the boundaries Forget of r1 passes in the journal twoRuns makes: gone's folder
// is removed before r1's.
func forgetStops() []string {
	return []string{"before list", "after list", "after copies", "after copies"}
}

func forget(dirPath, rootPath, nth string) error {
	j, _, err := openBoth(dirPath, rootPath)
	if err != nil {
		return err
	}
	counting, k := true, 0
	if err := stopAt(j, nth, &counting, &k); err != nil {
		return err
	}
	if err := j.Forget("r1"); err != nil {
		return err
	}
	fmt.Fprintln(os.Stdout, "end", k) //nolint:forbidigo // the child tells the test how many boundaries it passed
	return nil
}

// twoRuns ends the runs r0 and r1 done, each with the copies of four files, and puts beside their
// copies the folder gone, which no run names, and two names that are no run's folder.
func (f *fixture) twoRuns() {
	f.t.Helper()
	for _, id := range []string{"r0", "r1"} {
		f.plant(oldFiles())
		c, err := f.j.Begin(id, f.root, nil)
		must(f.t, err)
		must(f.t, four(c))
		must(f.t, c.Done())
	}
	for _, d := range []string{"gone", "a.b"} {
		must(f.t, f.dir.Mkdir(filepath.Join("copies", d), 0o700))
		must(f.t, f.dir.WriteFile(filepath.Join("copies", d, "1"), []byte("old"), 0o600))
	}
	must(f.t, f.dir.WriteFile(filepath.Join("copies", "file"), nil, 0o600))
}

// copies fails the test unless the folder of copies holds these names, and no more.
func (f *fixture) copies(what string, want ...string) {
	f.t.Helper()
	entries, err := fs.ReadDir(f.dir.FS(), "copies")
	must(f.t, err)
	var got []string
	for _, e := range entries {
		got = append(got, e.Name())
	}
	if !slices.Equal(got, want) {
		f.t.Errorf("%s: copies holds %q, and want %q", what, got, want)
	}
}

// listed fails the test unless the journal lists these runs, newest first, each with every copy
// its records name.
func (f *fixture) listed(what string, want ...string) {
	f.t.Helper()
	runs, err := f.j.Runs()
	must(f.t, err)
	var got []string
	for _, r := range runs {
		got = append(got, r.ID)
		if len(r.Kept) != len(names()) {
			f.t.Errorf("%s: run %s names %d copies, and want %d", what, r.ID, len(r.Kept), len(names()))
		}
		for _, k := range r.Kept {
			b, err := f.dir.ReadFile(filepath.FromSlash(k.Copy))
			if err != nil || k.Existed && sha256.Sum256(b) != k.Before || !k.Existed && len(b) != 0 {
				f.t.Errorf("%s: run %s is in the journal without its copy %s: %q, %v", what, r.ID, k.Copy, b, err)
			}
		}
	}
	if !slices.Equal(got, want) {
		f.t.Errorf("%s: the journal lists %q, and want %q", what, got, want)
	}
}

// What it costs when this fails: a stop in the middle of a Forget leaves a run in the journal that
// Undo can no longer take back, or old bytes in the journal's folder that nothing ever removes.
func TestAForgetStoppedAtAnyPointLosesNoCopyARunNames(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.twoRuns()
	out, err := childCmd(t, "forget", f.dirPath, f.rootPath, "0").Output()
	if want := fmt.Sprintln("end", len(forgetStops())); err != nil || string(out) != want {
		t.Fatalf("never killed, the child answered %q, %v; want %q", out, err, want)
	}
	f.listed("after a whole Forget", "r0")
	f.copies("after a whole Forget", "a.b", "file", "r0")
	for i, stop := range forgetStops() {
		t.Run(fmt.Sprintf("%d %s", i+1, stop), func(t *testing.T) {
			t.Parallel()
			f := newFixture(t)
			f.twoRuns()
			if at := killed(t, childCmd(t, "forget", f.dirPath, f.rootPath, strconv.Itoa(i+1))); at != stop {
				t.Fatalf("the child stopped at %q, and want %q", at, stop)
			}
			if stop == "before list" {
				f.listed("killed", "r1", "r0")
				f.copies("killed", "a.b", "file", "gone", "r0", "r1")
				must(t, f.j.Forget("r1"))
			} else {
				f.listed("killed", "r0")
				if i == 2 { // a stop inside the removal of r1's folder, with one of its copies gone
					must(t, f.dir.Remove(filepath.Join("copies", "r1", "1")))
				}
				is(t, "the next Forget", f.j.Forget("r1"), fs.ErrNotExist)
			}
			f.listed("after the next Forget", "r0")
			f.copies("after the next Forget", "a.b", "file", "r0")
		})
	}
}

// What it costs when this fails: a run whose id was forgotten once cannot begin, and is left open
// in the journal, or its folder holds another run's old bytes beside its own.
func TestABeginTakesAwayTheCopiesAStoppedForgetLeft(t *testing.T) {
	t.Parallel()
	for _, id := range []string{"r1", "R1"} {
		f := newFixture(t)
		f.twoRuns()
		if at := killed(t, childCmd(t, "forget", f.dirPath, f.rootPath, "2")); at != "after list" {
			t.Fatalf("the child stopped at %q, and want after list", at)
		}
		f.copies("killed", "a.b", "file", "gone", "r0", "r1")
		c, err := f.j.Begin(id, f.root, nil)
		if err != nil {
			t.Fatalf("Begin(%q) after a stopped Forget = %v", id, err)
		}
		want := []string{"a.b", "file", "gone", "r0", id}
		slices.Sort(want)
		f.copies("begun", want...)
		entries, err := fs.ReadDir(f.dir.FS(), "copies/"+id)
		if err != nil || len(entries) != 0 {
			t.Errorf("%s begins with %d old copies, %v; want none", id, len(entries), err)
		}
		must(t, c.Replace("a", []byte("a newer")))
		must(t, c.RollBack())
		f.want(newFiles())
	}
}

// What it costs when this fails: a program is told a Forget failed, takes the run for one it can
// still undo, and never learns that old bytes are left.
func TestAForgetThatCannotRemoveTheCopiesSaysTheRunIsForgotten(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.twoRuns()
	f.j.boundary = func(at string) {
		if at == "after list" { // a link in place of the folder of copies, which no removal goes through
			must(t, f.dir.Rename("copies", "moved"))
			must(t, os.Symlink("moved", filepath.Join(f.dirPath, "copies")))
		}
	}
	err := f.j.Forget("r1")
	f.j.boundary = nil
	is(t, "Forget through a link", err, confine.ErrOutside)
	if err == nil || !strings.Contains(err.Error(), `run "r1" is forgotten`) || errors.Is(err, fs.ErrNotExist) {
		t.Errorf("Forget through a link says %v, and want that the run is forgotten", err)
	}
	must(t, f.dir.Remove("copies"))
	must(t, f.dir.Rename("moved", "copies"))
	f.listed("after a removal that failed", "r0")
	f.copies("after a removal that failed", "a.b", "file", "gone", "r0", "r1")
	is(t, "the next Forget", f.j.Forget("r1"), fs.ErrNotExist)
	f.copies("after the next Forget", "a.b", "file", "r0")
}
