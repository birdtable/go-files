package confine_test

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"

	"github.com/birdtable/go-files/confine"
)

// reuseTries is how many folders the reuse row makes, at most, to find one that takes a removed
// folder's inode. ext4 gives a new folder the lowest free inode of its parent's group, so the
// first is that one where nothing else was freed below it.
const reuseTries = 256

// TestResolveViaHandsOutAFolderMadeAfterOneItHandedOutWasRemoved walks p/a/x/../../b. The walk
// hands out a as it looks at x, lets go of it at the second .., and before it looks at b, a is
// removed with x and folders are made in p until one takes a's inode, which is renamed b; off
// Windows, a/x is made again after, new folders, so the system's own look at the path finds b too.
// While the walk holds a handed-out folder's handle its inode is not freed, so no folder takes it,
// and b, a folder the caller has not judged, is handed out. Without that handle, ext4 gives a's
// inode to a new folder at once, and b would be passed over as a, handed out already. A walk of
// p/a/../b never hands out a, as the walk goes up from a .. without a look below it, so its handle
// is let go with or without the fix and its inode taken either way. It runs on every system, and where the system gives no new
// folder a removed one's file ID, reuseNone says why, the row logs it, and b, a new file ID, is
// handed out as any new folder is.
func TestResolveViaHandsOutAFolderMadeAfterOneItHandedOutWasRemoved(t *testing.T) {
	t.Parallel()
	base := resolvedTemp(t)
	p, a, b := at(base, "p"), at(base, "p", "a"), at(base, "p", "b")
	x := at(a, "x")
	if err := os.MkdirAll(x, 0o755); err != nil {
		t.Fatal(err)
	}
	was, err := os.Lstat(a)
	if err != nil {
		t.Fatal(err)
	}
	made, reused := 0, false
	seam := func(step, name string) {
		if step != "look" || name != b || made > 0 {
			return
		}
		if err := os.RemoveAll(a); err != nil {
			t.Fatal(err)
		}
		// Once b is made, a/x is made again, new folders: off Windows the system's own look at
		// p/a/x/../../b goes through them, and with none it would refuse the walk's answer as
		// changed. Windows takes each .. by name, and may hold a's name until the walk lets go of
		// its handle.
		defer func() {
			if runtime.GOOS == "windows" {
				return
			}
			if err := os.MkdirAll(x, 0o755); err != nil {
				t.Fatal(err)
			}
		}()
		for made = 1; made <= reuseTries; made++ {
			c := at(p, fmt.Sprintf("c%d", made))
			if err := os.Mkdir(c, 0o755); err != nil {
				t.Fatal(err)
			}
			fi, err := os.Lstat(c)
			if err != nil {
				t.Fatal(err)
			}
			if os.SameFile(fi, was) {
				reused = true
				if err := os.Rename(c, b); err != nil {
					t.Fatal(err)
				}
				return
			}
		}
		if err := os.Mkdir(b, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	var got []string
	sep := string(filepath.Separator)
	path := x + sep + ".." + sep + ".." + sep + "b"
	answer, err := confine.ResolveViaSwapped(path, func(name string, _ fs.FileInfo) error {
		got = append(got, name)
		return nil
	}, seam)
	if err != nil || answer != b {
		t.Fatalf("ResolveVia of %s = %q, %v, want %s", path, answer, err, b)
	}
	if !slices.Contains(got, b) {
		t.Errorf("ResolveVia of %s handed out %v, not %s, a folder made after a was handed out and removed (a new folder took a's inode: %v)", path, got, b, reused)
	}
	t.Logf("a new folder took a's inode: %v, after %d made", reused, made)
	if !reused && reuseNone != "" {
		t.Logf("the race is not set up here: %s", reuseNone)
	}
}
