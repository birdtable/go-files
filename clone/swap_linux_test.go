package clone

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

// What it costs when this fails: an account that may write dst's parent renames the folder Tree
// made away and puts a link to a folder of the caller's at its name, and Tree clones into that
// folder, chmods it to src's mode, or on a failure opens and empties it.
func TestTreeRefusesADstSwappedForALinkAfterItsMkdir(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		why    string
		inside bool // the link is relative, to a folder in dst's parent, so a root at the parent follows it
	}{
		{"a link to a folder beside dst", true},
		{"a link to a folder outside dst's parent", false},
	} {
		dir := t.TempDir()
		src, dst, moved := filepath.Join(dir, "src"), filepath.Join(dir, "dst"), filepath.Join(dir, "moved")
		if err := os.Mkdir(src, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(src, "a"), []byte("a"), 0o600); err != nil {
			t.Fatal(err)
		}
		mine := filepath.Join(t.TempDir(), "mine")
		link := mine
		if c.inside {
			mine, link = filepath.Join(dir, "mine"), "mine" // os.Root refuses an absolute link itself
		}
		if err := os.Mkdir(mine, 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(mine, "keep"), []byte("keep"), 0o600); err != nil {
			t.Fatal(err)
		}
		swap := func() {
			if err := os.Rename(dst, moved); err != nil {
				t.Error(err)
			}
			if err := os.Symlink(link, dst); err != nil {
				t.Error(err)
			}
		}
		if err := treeReached(t.Context(), src, dst, reached{made: swap}); err == nil || errors.Is(err, ErrNoClone) {
			t.Errorf("%s: %v, want refused, and not with ErrNoClone", c.why, err)
		}
		entries, err := os.ReadDir(mine)
		if err != nil || len(entries) != 1 || entries[0].Name() != "keep" {
			t.Errorf("%s: the caller's folder holds %v (%v), want only keep", c.why, entries, err)
		}
		if info, err := os.Lstat(mine); err != nil || info.Mode().Perm() != 0o750 {
			t.Errorf("%s: the caller's folder is %v (%v), want its mode 0750 as it was", c.why, info, err)
		}
		if info, err := os.Lstat(dst); err != nil || info.Mode()&os.ModeSymlink == 0 {
			t.Errorf("%s: dst is %v (%v), want the link left as it is", c.why, info, err)
		}
		if _, err := os.Lstat(moved); err != nil {
			t.Errorf("%s: the folder renamed away: %v, want it left as it is", c.why, err)
		}
	}
}

// What it costs when this fails: an account that may write a folder inside src renames a folder of
// src's away while the walk is at it and puts a link at its name, and the clone of that folder
// takes the link's mode, 0777, opening what src closed to every account, or the contents of
// another folder of src.
func TestTreeHoldsEachFolderOfSrcToBeTheOneLookedAt(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		why    string
		target string // the link's target, beside sub in src
		cloned bool   // the link reaches sub itself, so the clone is sub's, with sub's mode
	}{
		{"a link to sub, renamed away", "away", true},
		{"a link to another folder of src", "open", false},
	} {
		dir := t.TempDir()
		src, dst := filepath.Join(dir, "src"), filepath.Join(dir, "dst")
		sub, open := filepath.Join(src, "sub"), filepath.Join(src, "open")
		for _, d := range []string{src, filepath.Join(sub, "inner"), filepath.Join(open, "other")} {
			if err := os.MkdirAll(d, 0o755); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.Chmod(sub, 0o700); err != nil {
			t.Fatal(err)
		}
		swapped := 0
		looked := func(name string) {
			if name != "sub" {
				return
			}
			swapped++
			if c.target == "away" {
				if err := os.Rename(sub, filepath.Join(src, "away")); err != nil {
					t.Error(err)
				}
			} else if err := os.Rename(sub, filepath.Join(dir, "away")); err != nil {
				t.Error(err)
			}
			if err := os.Symlink(c.target, sub); err != nil {
				t.Error(err)
			}
		}
		err := treeReached(t.Context(), src, dst, reached{looked: looked})
		if swapped != 1 {
			t.Fatalf("%s: the walk looked at sub %d times, want once", c.why, swapped)
		}
		if !c.cloned {
			if err == nil || errors.Is(err, ErrNoClone) {
				t.Errorf("%s: %v, want refused, and not with ErrNoClone", c.why, err)
			}
			if _, err := os.Lstat(dst); !errors.Is(err, fs.ErrNotExist) {
				t.Errorf("%s: dst is there (%v), want it removed", c.why, err)
			}
			continue
		}
		if err != nil {
			t.Errorf("%s: %v, want sub cloned", c.why, err)
			continue
		}
		info, err := os.Lstat(filepath.Join(dst, "sub"))
		if err != nil || !info.IsDir() || info.Mode().Perm() != 0o700 {
			t.Errorf("%s: the clone's sub is %v (%v), want a folder of mode 0700, as sub", c.why, info, err)
		}
		if _, err := os.Lstat(filepath.Join(dst, "sub", "inner")); err != nil {
			t.Errorf("%s: the clone's sub has no inner (%v), want sub's contents", c.why, err)
		}
	}
}

// What it costs when this fails: a dst beneath src that check does not see, as through a bind
// mount, is walked as a folder of src, so the walk clones dst into itself one folder deeper each
// time until the file system refuses.
func TestTheWalkRefusesDstMetAsAFolderOfSrc(t *testing.T) {
	t.Parallel()
	src := t.TempDir()
	dst := filepath.Join(src, "dst")
	// A walk that enters dst would go one folder deeper each time, as os.Root opens one name at a
	// time and meets no path limit, so the first folder it opens ends it.
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	looked := 0
	err := treeChecked(ctx, src, dst, reached{looked: func(string) { looked++; cancel() }})
	if err == nil || errors.Is(err, ErrNoClone) || errors.Is(err, fs.ErrExist) || errors.Is(err, context.Canceled) {
		t.Errorf("a walk of src with dst inside it: %v, want refused, neither ErrNoClone, fs.ErrExist nor the walk cancelled", err)
	}
	if looked != 0 {
		t.Errorf("the walk opened %d folders of src, want none: dst is src's only folder", looked)
	}
	if _, err := os.Lstat(dst); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("dst is there (%v), want it removed", err)
	}
}
