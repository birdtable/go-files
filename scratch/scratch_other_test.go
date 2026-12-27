//go:build !windows

package scratch

import (
	"io/fs"
	"testing"

	"github.com/birdtable/go-files/filestest"
	"github.com/birdtable/go-files/lock"
)

// modeBits says a folder's permission bits are what decide who reaches it, so a test reads them.
const modeBits = true

// What it costs when this fails: a sweep waits for good on a pipe planted at a lock file's name.
func TestAPipeInPlaceOfALockFileIsLeft(t *testing.T) {
	t.Parallel()
	_, root := base(t)
	filestest.PipeIn(t, root, dead+".lock", 0o600)
	must(t, root.Mkdir(dead, 0o700))
	for _, dry := range []bool{true, false} {
		found(t, "with a pipe", root, Options{Dry: dry}, dead+" err")
		holds(t, "swept", root, dead, dead+".lock")
	}
}

// What it costs when this fails: a lock file is removed with its lock let go, from under another
// process that has taken the lock by then, and a third can take the same lock beside it.
func TestALockFileNeverGoesWithoutItsLock(t *testing.T) {
	t.Parallel()
	_, root := base(t)
	leave(t, root, dead, dead+".lock")
	l, err := lock.TakeIn(root, dead+".lock", "")
	must(t, err)
	refused := func(string) error { return fs.ErrPermission }
	if err := dropLock(root, dead+".lock", l, refused); err != nil {
		t.Errorf("the removal with a lock file that stays = %v, and want nil", err)
	}
	holds(t, "refused under the lock", root, dead, dead+".lock")
	found(t, "the next sweep", root, Options{}, dead)
	holds(t, "the next sweep", root)
}
