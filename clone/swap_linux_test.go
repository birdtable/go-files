package clone

import (
	"errors"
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
		if err := treeReached(t.Context(), src, dst, swap); err == nil || errors.Is(err, ErrNoClone) {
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
