package filestest_test

import (
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"testing"

	"github.com/birdtable/go-files/filestest"
)

// cache makes a tree at dir as a module cache's is: a folder, a file and a program in it, and a
// folder with a file below it.
func cache(t *testing.T, dir string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(dir, "sub"), 0o750); err != nil {
		t.Fatal(err)
	}
	filestest.WriteFile(t, filepath.Join(dir, "go.mod"), []byte("module m\n"))
	filestest.WriteProgram(t, filepath.Join(dir, "run"), []byte("#!/bin/sh\n"))
	filestest.WriteFile(t, filepath.Join(dir, "sub", "a.go"), []byte("package a\n"))
}

// modes is the mode of every name at and beneath dir.
func modes(t *testing.T, dir string) map[string]fs.FileMode {
	t.Helper()
	got := map[string]fs.FileMode{}
	err := filepath.WalkDir(dir, func(path string, _ fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		fi, err := os.Lstat(path)
		if err != nil {
			return fmt.Errorf("look at %s: %w", path, err)
		}
		got[path] = fi.Mode()
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// ReadOnly takes the write bits of a folder and all beneath it, on Windows as the read-only
// attribute, and at the test's end each name that is still there has the mode it had, a path given
// twice and one inside another among them.
//
// What it costs when this fails: a test that a program removes a module cache passes on a tree any
// remove would take, or t.TempDir cannot remove its folder and the test fails at its end.
func TestReadOnlyPutsBackTheModesOfWhatIsLeft(t *testing.T) {
	t.Parallel()
	tree := filepath.Join(t.TempDir(), "mod")
	cache(t, tree)
	had := modes(t, tree)
	r := (&recorder{TB: t}).run(func(r *recorder) {
		filestest.ReadOnly(r, tree, filepath.Join(tree, "sub"), filepath.Join(tree, "go.mod"), tree)
	})
	if r.failed {
		t.Errorf("ReadOnly failed the test, saying %q", r.said)
	}
	for path, mode := range modes(t, tree) {
		if mode.Perm()&0o222 != 0 {
			t.Errorf("%s is %v after ReadOnly, and want no write bit", path, mode)
		}
	}
	r.end()
	if now := modes(t, tree); r.failed || !maps.Equal(now, had) {
		t.Errorf("at the test's end: failed %v, said %q, the tree holds %v, and want %v", r.failed, r.said, now, had)
	}
	if err := os.RemoveAll(tree); err != nil {
		t.Errorf("os.RemoveAll at the test's end: %v", err)
	}
}

// ReadOnly fails the test, saying the path, for one that is missing and one that is a link, and
// follows no link beneath a folder, so what a link leads to keeps its mode.
//
// What it costs when this fails: a test's fixture with a link in it takes the write bits of a file
// outside the test's folder.
func TestReadOnlyRefusesAMissingPathAndFollowsNoLink(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	tree, outside, link := filepath.Join(base, "mod"), filepath.Join(base, "outside"), filepath.Join(base, "link")
	cache(t, tree)
	filestest.WriteFile(t, outside, []byte("x"))
	for _, at := range []string{link, filepath.Join(tree, "planted")} {
		if err := os.Symlink(outside, at); err != nil {
			t.Fatal(err)
		}
	}
	had := modes(t, outside)
	for _, path := range []string{filepath.Join(base, "missing"), link} {
		r := (&recorder{TB: t}).run(func(r *recorder) { filestest.ReadOnly(r, path) })
		r.end()
		if !r.failed || !r.says(path) {
			t.Errorf("ReadOnly(%s): failed %v, said %q, and want the test failed saying the path", path, r.failed, r.said)
		}
	}
	r := (&recorder{TB: t}).run(func(r *recorder) { filestest.ReadOnly(r, tree) })
	if now := modes(t, outside); r.failed || !maps.Equal(now, had) {
		t.Errorf("ReadOnly of a folder with a link in it: failed %v, said %q, the link's target is %v, and want %v", r.failed, r.said, now, had)
	}
	r.end()
	if r.failed {
		t.Errorf("at the test's end: said %q, and want no failure", r.said)
	}
}

// Where the program put a file, or a link to another folder, in place of a folder ReadOnly changed,
// the test's end fails nothing, and gives no name reached through the link the mode of the one that
// was there.
//
// What it costs when this fails: a test of a program that rightly replaces a read-only folder fails
// at its end, or the end changes the mode of a file ReadOnly never touched.
func TestReadOnlyLeavesWhatTookAFoldersPlace(t *testing.T) {
	t.Parallel()
	for _, kind := range []string{"a file", "a link"} {
		t.Run(kind, func(t *testing.T) {
			t.Parallel()
			base := t.TempDir()
			tree, other := filepath.Join(base, "mod"), filepath.Join(base, "other")
			sub := filepath.Join(tree, "sub")
			cache(t, tree)
			if err := os.Mkdir(other, 0o700); err != nil {
				t.Fatal(err)
			}
			filestest.WriteFile(t, filepath.Join(other, "a.go"), []byte("package b\n"))
			r := (&recorder{TB: t}).run(func(r *recorder) { filestest.ReadOnly(r, tree) })
			for _, path := range []string{tree, sub} {
				if err := os.Chmod(path, 0o700); err != nil {
					t.Fatal(err)
				}
			}
			if err := os.RemoveAll(sub); err != nil {
				t.Fatal(err)
			}
			if kind == "a file" {
				filestest.WriteFile(t, sub, []byte("x"))
			} else if err := os.Symlink(filepath.Join("..", "other"), sub); err != nil {
				t.Fatal(err)
			}
			if err := os.Chmod(filepath.Join(other, "a.go"), 0o400); err != nil {
				t.Fatal(err)
			}
			had := modes(t, other)
			r.end()
			if now := modes(t, other); r.failed || !maps.Equal(now, had) {
				t.Errorf("at the test's end: failed %v, said %q, the other folder is %v, and want no failure and %v", r.failed, r.said, now, had)
			}
		})
	}
}
