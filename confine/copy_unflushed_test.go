//go:build linux || darwin || freebsd || windows

package confine

import (
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// copied is one name of a copy as a test compares it: its type and mode, its bytes where it is a
// file, and its target where it is a link, relative to the copy's folder where it is absolute.
type copied struct {
	mode   fs.FileMode
	bytes  string
	target string
}

// copiedTree answers each name below dir, read with no link followed, and the folders among them.
func copiedTree(t *testing.T, dir string) (map[string]copied, []string) {
	t.Helper()
	tree, folders := map[string]copied{}, []string(nil)
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || p == dir {
			return err
		}
		name, err := filepath.Rel(dir, p)
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		c := copied{mode: info.Mode()}
		switch {
		case linkKind(info.Mode()) != "":
			if c.target, err = os.Readlink(p); err == nil && filepath.IsAbs(c.target) {
				c.target, err = filepath.Rel(dir, c.target)
			}
		case info.IsDir():
			folders = append(folders, name)
		default:
			var b []byte
			b, err = os.ReadFile(p)
			c.bytes = string(b)
		}
		tree[filepath.ToSlash(name)] = c
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return tree, folders
}

// The copy filestest takes, copyTreeUnflushed, differs from CopyTree in its flushes alone: over one
// tree each makes the same names, with the same bytes, modes and links, the owner-only list on each
// folder on Windows, and refuses a link that leads outside alike, and only CopyTree flushes the
// folder above each folder it makes.
//
// What it costs when this fails: a test's fixture is copied with other modes or links than a
// program's copy, or refused where the program's is not, so the test passes on a tree the program
// never makes; or a program's CopyTree stops flushing, and a power cut loses a folder it said it made.
func TestTheCopyThatFlushesNothingDiffersFromCopyTreeInItsFlushesAlone(t *testing.T) {
	t.Parallel()
	for _, row := range []struct {
		name  string
		plant func(t *testing.T, from string)
		want  error
		at    string
	}{
		{"files, a program and an empty folder", func(t *testing.T, from string) {
			t.Helper()
			for _, dir := range []string{filepath.Join("sub", "deep"), "none"} {
				if err := os.MkdirAll(filepath.Join(from, dir), 0o755); err != nil {
					t.Fatal(err)
				}
			}
			for name, mode := range map[string]fs.FileMode{"a.txt": 0o644, filepath.Join("sub", "deep", "b.txt"): 0o600, "run.exe": 0o755} {
				if err := os.WriteFile(filepath.Join(from, name), []byte(name), mode); err != nil {
					t.Fatal(err)
				}
			}
		}, nil, ""},
		{"links inside, to a folder and a file", func(t *testing.T, from string) {
			t.Helper()
			if err := os.MkdirAll(filepath.Join(from, "real"), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(from, "real", "f.txt"), []byte("f"), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := LinkFolder(rootAt(t, from), filepath.Join(from, "real"), "abs"); err != nil {
				t.Fatal(err)
			}
			PlantLink(t, filepath.Join("real", "f.txt"), filepath.Join(from, "file"))
		}, nil, ""},
		{"a link that leads outside", func(t *testing.T, from string) {
			t.Helper()
			if err := os.Mkdir(filepath.Join(from, "sub"), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := LinkFolder(rootAt(t, from), t.TempDir(), "out"); err != nil {
				t.Fatal(err)
			}
		}, ErrOutside, "out"},
	} {
		from := t.TempDir()
		row.plant(t, from)
		var trees [2]map[string]copied
		var folders [2][]string
		for i, unflushed := range []bool{false, true} {
			to, flushes := t.TempDir(), 0
			err := copyTreeAs(rootAt(t, to), rootAt(t, from), func(step string) {
				if step == stepFlushed {
					flushes++
				}
			}, unflushed)
			if row.want == nil && err != nil || row.want != nil && !errors.Is(err, row.want) {
				t.Fatalf("%s: the copy, unflushed %t: %v, and want %v", row.name, unflushed, err, row.want)
			}
			if pe, ok := errors.AsType[*fs.PathError](err); row.want != nil && (!ok || pe.Path != row.at) {
				t.Errorf("%s: the copy, unflushed %t: %v, and want an *fs.PathError naming %s", row.name, unflushed, err, row.at)
			}
			trees[i], folders[i] = copiedTree(t, to)
			ownerOnlyFolders(t, to, folders[i])
			want := len(folders[i])
			if unflushed {
				want = 0
			}
			if flushes != want {
				t.Errorf("%s: the copy, unflushed %t, flushed %d folders, and want %d", row.name, unflushed, flushes, want)
			}
		}
		if !maps.Equal(trees[0], trees[1]) || !slices.Equal(folders[0], folders[1]) {
			t.Errorf("%s: CopyTree made\n%v\nand the copy that flushes nothing\n%v", row.name, trees[0], trees[1])
		}
		if row.want == nil && len(trees[0]) == 0 {
			t.Errorf("%s: the copies are empty", row.name)
		}
	}
}
