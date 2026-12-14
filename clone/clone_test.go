//go:build darwin || linux

package clone_test

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/birdtable/go-files/clone"
)

// What it costs when this fails: Tree writes into, or over, a dst that is there already.
func TestTreeRefusesADstThatExistsAndLeavesItAsItIs(t *testing.T) {
	t.Parallel()
	src, dst := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(src, "a"), []byte("a"), 0o600); err != nil {
		t.Fatal(err)
	}
	mark := filepath.Join(dst, "mark")
	if err := os.WriteFile(mark, []byte("mine"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := clone.Tree(t.Context(), src, dst); !errors.Is(err, fs.ErrExist) || errors.Is(err, clone.ErrNoClone) {
		t.Errorf("Tree onto a folder that is there: %v, want fs.ErrExist and not ErrNoClone", err)
	}
	entries, err := os.ReadDir(dst)
	if err != nil || len(entries) != 1 || entries[0].Name() != "mark" {
		t.Errorf("dst holds %v (%v), want only mark", entries, err)
	}
}

// What it costs when this fails: Tree clones what a symlink points at, or a file, or makes a dst
// in a parent that is not there, or goes on after its context is done.
func TestTreeRefusesWhatIsNotAFolderOrHasNoParentOrIsCancelled(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	src := filepath.Join(dir, "src")
	if err := os.Mkdir(src, 0o755); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(src, "a")
	if err := os.WriteFile(file, []byte("a"), 0o600); err != nil {
		t.Fatal(err)
	}
	type refusal struct {
		why      string
		ctx      context.Context
		src, dst string
		want     error // nil: a plain error, neither ErrNoClone nor fs.ErrExist
	}
	cancelled, cancel := context.WithCancel(t.Context())
	cancel()
	cases := []refusal{
		{"a file", t.Context(), file, filepath.Join(dir, "b"), nil},
		{"no src", t.Context(), filepath.Join(dir, "none"), filepath.Join(dir, "c"), fs.ErrNotExist},
		{"no parent of dst", t.Context(), src, filepath.Join(dir, "none", "d"), fs.ErrNotExist},
		{"a cancelled context", cancelled, src, filepath.Join(dir, "e"), context.Canceled},
	}
	link := filepath.Join(dir, "link")
	if err := os.Symlink("src", link); err == nil {
		cases = append(cases, refusal{"a symlink to a folder", t.Context(), link, filepath.Join(dir, "a"), nil})
	} else {
		t.Logf("no symlink here (%v), so the symlink case shows nothing", err)
	}
	for _, c := range cases {
		err := clone.Tree(c.ctx, c.src, c.dst)
		switch {
		case err == nil:
			t.Errorf("%s: cloned, want refused", c.why)
		case errors.Is(err, clone.ErrNoClone) || errors.Is(err, fs.ErrExist):
			t.Errorf("%s: %v, want neither ErrNoClone nor fs.ErrExist", c.why, err)
		case c.want != nil && !errors.Is(err, c.want):
			t.Errorf("%s: %v, want %v", c.why, err, c.want)
		}
		if _, err := os.Lstat(c.dst); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("%s: dst %s is there (%v), want none made", c.why, c.dst, err)
		}
	}
}
