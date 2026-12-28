package scratch

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	"golang.org/x/sys/windows" //nolint:depguard // arch.ports.24: a file is held open to delete it, as its removal holds it, by no other package

	"github.com/birdtable/go-files/lock"
)

// modeBits says a folder's permission bits are what decide who reaches it: on Windows a folder has
// a list, and no mode bits to read back.
const modeBits = false

// asked is a context that calls first each time its Done is asked for: lock.WaitIn asks once it has
// the lock file open and has found the lock held.
type asked struct {
	context.Context

	first func()
}

func (a asked) Done() <-chan struct{} {
	a.first()
	return a.Context.Done()
}

// Another run waits for the lock with the lock file open, so it wins the lock as soon as dropLock
// lets it go, before or while dropLock removes the file.
//
// What it costs when this fails: the lock file goes from under the run that holds its lock by then,
// and a third takes the same lock beside it; or a run whose work went well ends in an error.
func TestOnWindowsALockFileStaysWithTheRunThatWinsItsLock(t *testing.T) {
	t.Parallel()
	const lockFile = dead + ".lock"
	_, root := base(t)
	ours, err := lock.TakeIn(root, lockFile, "")
	must(t, err)
	ctx, stop := context.WithTimeout(t.Context(), time.Minute) // a bound for a test that fails, and no wait
	defer stop()
	var (
		theirs *lock.Lock
		failed error
		ended  = make(chan struct{})
		waits  = make(chan struct{})
	)
	watched := asked{ctx, sync.OnceFunc(func() { close(waits) })}
	begun := func(name string) error {
		go func() {
			defer close(ended)
			theirs, failed = lock.WaitIn(watched, root, lockFile, "")
		}()
		select {
		case <-waits:
		case <-ended:
		}
		return root.Remove(name)
	}
	if err := dropLock(root, lockFile, ours, begun); err != nil {
		t.Errorf("the removal with a lock file another run has open = %v, and want nil", err)
	}
	<-ended
	must(t, failed)
	third, err := lock.TakeIn(root, lockFile, "")
	if !lock.IsHeld(err) {
		t.Errorf("a third take beside the run that won the lock = %v, and want it held", err)
	}
	holds(t, "while the other run holds the lock", root, lockFile)
	must(t, errors.Join(third.Release(), theirs.Release()))
	found(t, "once the other run let go", root, Options{})
	holds(t, "once the other run let go", root)
}

// remover opens the file or empty folder at path as a process that is about to remove it does: to
// delete it, sharing all. mark marks it for deletion, without POSIX semantics, so that the name
// stays, and each open of it is refused, until let closes the handle, once; the test's end does too.
func remover(t *testing.T, path string) (mark, let func()) {
	t.Helper()
	name, err := windows.UTF16PtrFromString(path)
	must(t, err)
	h, err := windows.CreateFile(name, windows.DELETE|windows.FILE_READ_ATTRIBUTES,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, nil,
		windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS|windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	must(t, err)
	mark = func() {
		del := byte(1) // FILE_DISPOSITION_INFO's DeleteFile
		must(t, windows.SetFileInformationByHandle(h, windows.FileDispositionInfo, &del, 1))
		if _, err := os.Lstat(path); !errors.Is(err, windows.ERROR_ACCESS_DENIED) {
			t.Fatalf("a look at %s, marked for deletion and held open, = %v, and want ERROR_ACCESS_DENIED", path, err)
		}
	}
	let = sync.OnceFunc(func() {
		if err := windows.CloseHandle(h); err != nil {
			t.Errorf("close the handle that removes %s: %v", path, err)
		}
	})
	t.Cleanup(let)
	return mark, let
}

// What it costs when this fails: a sweep beside the end of a run that went well answers that
// its folder could not be removed, when it is gone.
func TestOnWindowsASweepAnswersNothingForANameThatIsJustGoing(t *testing.T) {
	t.Parallel()
	for what, going := range map[string]string{"the lock file": dead + ".lock", "the folder": dead} {
		dir, root := base(t)
		must(t, root.WriteFile(dead+".lock", nil, 0o600))
		if going == dead {
			must(t, root.Mkdir(dead, 0o700))
		}
		mark, let := remover(t, filepath.Join(dir, going))
		mark()
		found(t, "a dry sweep while "+what+" is going", root, Options{Dry: true})
		found(t, "a sweep while "+what+" is going", root, Options{})
		let()
		holds(t, "once "+what+" is gone", root)
	}
}

// The remover has the lock file open, not yet marked, at each take, and marks it after the last.
//
// What it costs when this fails: as above, where the takes all fall before the removal's end.
func TestOnWindowsALockFileIsLookedAtOnceMoreAfterTheLastTake(t *testing.T) {
	t.Parallel()
	for _, dry := range []bool{true, false} {
		dir, root := base(t)
		must(t, root.WriteFile(dead+".lock", nil, 0o600))
		mark, _ := remover(t, filepath.Join(dir, dead+".lock"))
		var failed []int
		f, ok := sweepOne(root, dead+".lock", dead, dry, func(err error, try int) {
			if !errors.Is(err, windows.ERROR_SHARING_VIOLATION) {
				t.Errorf("take %d beside a remover = %v, and want ERROR_SHARING_VIOLATION", try, err)
			}
			if failed = append(failed, try); try == tries-1 {
				mark()
			}
		})
		if ok || len(failed) != tries || !slices.IsSorted(failed) {
			t.Errorf("dry %v: a lock file that goes after take %v = %v, %v, and want %d takes and nothing answered", dry, failed, f, ok, tries)
		}
	}
}

// What it costs when this fails: a sweep gives up on a lock file in the moment its removal takes,
// or never says one that stays held open.
func TestOnWindowsALockFileHeldOpenIsTriedAgainAndThenSaid(t *testing.T) {
	t.Parallel()
	dir, root := base(t)
	leave(t, root, dead, dead+".lock")
	_, let := remover(t, filepath.Join(dir, dead+".lock"))
	start := time.Now()
	all := found(t, "while the lock file is held open", root, Options{}, dead+" err")
	if took := time.Since(start); took < 635*time.Millisecond {
		t.Errorf("a lock file held open was given up after %v, and want 635 ms of waits", took)
	}
	if len(all) == 1 && !errors.Is(all[0].Err, windows.ERROR_SHARING_VIOLATION) {
		t.Errorf("a lock file held open is said as %v, and want ERROR_SHARING_VIOLATION", all[0].Err)
	}
	holds(t, "while the lock file is held open", root, dead, dead+".lock")
	let()
	found(t, "once it is let go", root, Options{}, dead)
	holds(t, "once it is let go", root)
}
