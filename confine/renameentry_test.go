//go:build linux || darwin || windows

package confine_test

import (
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/birdtable/go-files/confine"
)

// entries is each name below dir, slash-separated, with what is there, no link followed: a link or
// junction with its target, a file with its bytes, and anything else by its type.
func entries(t *testing.T, dir string) map[string]string {
	t.Helper()
	all := map[string]string{}
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || p == dir {
			return err
		}
		rel, err := filepath.Rel(dir, p)
		if err != nil {
			t.Fatal(err)
		}
		what := d.Type().String()
		if target, err := os.Readlink(p); err == nil {
			what += " to " + target
		} else if d.Type().IsRegular() {
			b, err := os.ReadFile(p)
			if err != nil {
				t.Fatal(err)
			}
			what += " " + string(b)
		}
		all[filepath.ToSlash(rel)] = what
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(all) == 0 {
		t.Fatalf("%s holds nothing", dir)
	}
	return all
}

// movedEntry runs RenameEntry of from to to in root, the folder dir, and holds that the entry is at
// to as it was at from, with all it holds when it is a folder, that from is gone, and that nothing
// else in dir changed.
func movedEntry(t *testing.T, root *os.Root, dir, from, to string) {
	t.Helper()
	want := map[string]string{}
	old, moved := filepath.ToSlash(from), 0
	for name, what := range entries(t, dir) {
		if rest, ok := strings.CutPrefix(name, old); ok && (rest == "" || rest[0] == '/') {
			name = filepath.ToSlash(to) + rest
			moved++
		}
		want[name] = what
	}
	if moved == 0 {
		t.Fatalf("%s is not there to be moved", from)
	}
	if err := confine.RenameEntry(root, from, to); err != nil {
		t.Errorf("RenameEntry(%s, %s): %v", from, to, err)
		return
	}
	if got := entries(t, dir); !maps.Equal(got, want) {
		t.Errorf("after RenameEntry(%s, %s) the folder holds %q, want %q", from, to, got, want)
	}
}

// RenameEntry moves a link to a file, to a folder and to nothing, a file with a second name, a plain
// file, and a folder with what it holds, to a free name in its folder and then in another, each as it
// is: a link keeps its target as written, the file keeps its other name, and what a link leads to is
// not touched.
//
// What it costs when this fails: a program that sets an entry aside before it removes it moves, and
// then removes, what a link leads to, or cannot set aside a link at all.
func TestRenameEntryMovesALinkAndAFileWithASecondNameAsTheyAre(t *testing.T) {
	t.Parallel()
	root, dir := folder(t)
	twins(t, dir)
	if held, err := os.ReadDir(filepath.Join(dir, "real")); err != nil || len(held) == 0 {
		t.Fatalf("the folder to be moved holds %d entries: %v", len(held), err)
	}
	tried := 0
	for _, name := range []string{"history.jsonl", "state", "dangling", "hard", "beside.txt", "real"} {
		aside := ".aside-" + name
		movedEntry(t, root, dir, name, aside)
		movedEntry(t, root, dir, aside, filepath.Join("deep", name))
		tried++
	}
	if tried != 6 {
		t.Fatalf("moved %d of 6 entries", tried)
	}
	hard, err := os.Lstat(filepath.Join(dir, "deep", "hard"))
	if err != nil {
		t.Fatal(err)
	}
	if twin, err := os.Lstat(filepath.Join(dir, "twin.txt")); err != nil || !os.SameFile(hard, twin) {
		t.Errorf("deep/hard and twin.txt are not one file any more: %v", err)
	}
}

// RenameEntry refuses a name that is there with fs.ErrExist, naming it, whatever is there and
// whatever is moved: a file, a folder, a link to a file, to a folder or to nothing, and a file with
// a second name, the moved file's own second name among them. Nothing moves.
//
// What it costs when this fails: an entry is moved over another, which is lost, or into the folder
// a link at the name leads to.
func TestRenameEntryRefusesATakenNameOfEachKind(t *testing.T) {
	t.Parallel()
	root, dir := folder(t)
	twins(t, dir)
	before := entries(t, dir)
	names := []string{"beside.txt", "real", "history.jsonl", "state", "dangling", "hard", "twin.txt"}
	tried := 0
	for _, from := range names {
		for _, to := range names {
			err := confine.RenameEntry(root, from, to)
			if !errors.Is(err, fs.ErrExist) || errors.Is(err, confine.ErrOutside) {
				t.Errorf("RenameEntry(%s, %s): %v, want fs.ErrExist", from, to, err)
			} else if pe, ok := errors.AsType[*fs.PathError](err); !ok || pe.Path != to {
				t.Errorf("RenameEntry(%s, %s): %v, want an *fs.PathError naming %s", from, to, err, to)
			}
			tried++
		}
	}
	if tried != 49 {
		t.Fatalf("tried %d of 49", tried)
	}
	if got := entries(t, dir); !maps.Equal(got, before) {
		t.Errorf("after the refusals the folder holds %q, want %q", got, before)
	}
}

// RenameEntry refuses, with an error matching ErrOutside, a link on the way to either name, a name
// that climbs or is not clean, and the root itself, and a missing entry with fs.ErrNotExist naming
// it. Nothing moves.
//
// What it costs when this fails: a folder that holds state -> .git has a move of state/HEAD take
// .git/HEAD, or a name from a file moves something outside the folder.
func TestRenameEntryRefusesALinkOnTheWayAndANameThatIsNotClean(t *testing.T) {
	t.Parallel()
	root, dir := folder(t)
	before := entries(t, dir)
	sep := string(filepath.Separator)
	cases := []struct{ what, from, to string }{
		{"through a link", filepath.Join("state", "HEAD"), "moved"},
		{"through a link below a folder", filepath.Join("deep", "via", "HEAD"), "moved"},
		{"to a name through a link", "beside.txt", filepath.Join("state", "moved")},
		{"of a link to a name through a link", "history.jsonl", filepath.Join("state", "moved")},
		{"of a link to a name through itself", "state", filepath.Join("state", "moved")},
		{"of a name that climbs", filepath.Join("..", "x"), "moved"},
		{"to a name that climbs", "history.jsonl", filepath.Join("..", "x")},
		{"of a name that is not clean", "real" + sep + ".." + sep + "beside.txt", "moved"},
		{"of the root", ".", "moved"},
		{"to the root", "history.jsonl", "."},
	}
	for _, c := range cases {
		if err := confine.RenameEntry(root, c.from, c.to); !errors.Is(err, confine.ErrOutside) {
			t.Errorf("RenameEntry %s: %v, want ErrOutside", c.what, err)
		}
	}
	if len(cases) != 10 {
		t.Fatalf("held %d cases", len(cases))
	}
	err := confine.RenameEntry(root, "gone", "moved")
	if pe, ok := errors.AsType[*fs.PathError](err); !ok || pe.Path != "gone" || !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("RenameEntry of a missing entry: %v, want fs.ErrNotExist naming gone", err)
	}
	if got := entries(t, dir); !maps.Equal(got, before) {
		t.Errorf("after the refusals the folder holds %q, want %q", got, before)
	}
}

// A change of case alone, of a link, of a file with a second name and of a plain file, is refused by
// RenameEntry with fs.ErrExist where the folder ignores case, as the name is there, and nothing
// moves; where the folder does not, it is another name, and the entry is moved to it.
//
// What it costs when this fails: a caller that relies on the refusal of a taken name is told that a
// move to a name that is there was made.
func TestRenameEntryTakesAChangeOfCaseAloneAsTheFolderDoes(t *testing.T) {
	t.Parallel()
	root, dir := folder(t)
	twins(t, dir)
	_, err := os.Lstat(filepath.Join(dir, "BESIDE.TXT"))
	folds := err == nil
	t.Logf("the folder ignores case: %t", folds)
	tried := 0
	for _, name := range []string{"history.jsonl", "state", "dangling", "hard", "beside.txt"} {
		upper := strings.ToUpper(name)
		tried++
		if !folds {
			movedEntry(t, root, dir, name, upper)
			continue
		}
		before := entries(t, dir)
		if err := confine.RenameEntry(root, name, upper); !errors.Is(err, fs.ErrExist) || errors.Is(err, confine.ErrOutside) {
			t.Errorf("RenameEntry(%s, %s): %v, want fs.ErrExist", name, upper, err)
		}
		if got := entries(t, dir); !maps.Equal(got, before) {
			t.Errorf("after RenameEntry(%s, %s) the folder holds %q, want %q", name, upper, got, before)
		}
	}
	if tried != 5 {
		t.Fatalf("tried %d of 5", tried)
	}
}
