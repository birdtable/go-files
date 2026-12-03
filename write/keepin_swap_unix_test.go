//go:build !windows

package write

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// KeepIn's copy that fails halfway is removed under the handle of the folder it was made in, by
// its last name: kept's folder swapped, between the make and the fill, for a link to another
// folder beneath the root that holds a file of the copy's name leaves that file as it was, and the
// half-made copy is gone from the folder first opened. The fill fails by Owner(-1, g) with a group
// this account is not in. Run as root, where that group is given and the fill does not fail, the
// row says so by name and holds what still holds there: the other folder's file untouched and the
// copy whole in the folder first opened.
//
// What it costs when this fails: whoever may write beneath the root swaps the copy's folder while
// a copy is filled, and the clean-up of a failed copy removes their chosen file of that name.
func TestKeepInRemovesAHalfMadeCopyUnderTheFolderItOpened(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	for _, d := range []string{"a", "b", "c"} {
		if err := os.Mkdir(filepath.Join(dir, d), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	put0(t, filepath.Join(dir, "a", "app.toml"), "kept bytes")
	put0(t, filepath.Join(dir, "c", "app.toml.v1"), "theirs")
	groups, err := os.Getgroups()
	if err != nil {
		t.Fatal(err)
	}
	notMine := 4242
	for slices.Contains(groups, notMine) || notMine == os.Getegid() {
		notMine++
	}
	root := openRoot(t, dir)
	swapped := false
	err = KeepIn(root, filepath.Join("a", "app.toml"), root, filepath.Join("b", "app.toml.v1"), Owner(-1, notMine), stepWith(func(at string) {
		if at != "copying" {
			return
		}
		if err := os.Rename(filepath.Join(dir, "b"), filepath.Join(dir, "opened")); err != nil {
			t.Fatal(err)
		}
		plantLink(t, "c", filepath.Join(dir, "b"))
		swapped = true
	}))
	if !swapped {
		t.Fatal(`KeepIn never reached "copying", so kept's folder was not swapped`)
	}
	holds(t, filepath.Join(dir, "c", "app.toml.v1"), "theirs")
	if os.Geteuid() == 0 {
		t.Logf("run as root, Owner(-1, %d) is given and the fill does not fail: %v", notMine, err)
		holds(t, filepath.Join(dir, "opened", "app.toml.v1"), "kept bytes")
		return
	}
	if err == nil {
		t.Fatalf("KeepIn with Owner(-1, %d), a group not this account's: no error, and want the fill refused", notMine)
	}
	alone(t, filepath.Join(dir, "opened"))
	alone(t, filepath.Join(dir, "c"), "app.toml.v1")
}
