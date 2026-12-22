//go:build darwin || dragonfly || freebsd || illumos || linux || netbsd || openbsd

package imagetest

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"golang.org/x/sys/unix" //nolint:depguard // arch.ports.24: the tests' turn is a flock, and its file is opened following no link; go-files is the platform library that holds the system calls
)

// Turn waits until no other test of this account, in this process or another, has the turn at the
// disk images, and takes it for t: one test at a time makes, uses and takes off its images. Made
// several at once, by five packages' test binaries, they slowed every file system call on a hosted
// Mac many times over, and makes and detaches failed busy (go-files' probe run 51147468255).
//
// The turn is the test's, not an image's: a test calls Turn once, before it registers its first
// Detach, however many images it makes, and a second call in one test waits for itself. Cleanups
// run last registered first, so the turn is given back once every Detach registered after it has
// run. A test that starts another test binary, which makes the image, leaves the turn to that one.
// A test sets a deadline of its own after Turn, so the wait takes nothing from it; go test's limit
// for the package runs on. The test's log says that it waited, and how long.
//
// The turn is a flock, which the kernel lets go when its process ends, however it ends. The file is
// in /tmp and not in os.TempDir, which testkit.Main makes each test binary's own.
func Turn(t testing.TB) {
	t.Helper()
	uid := os.Geteuid() //nolint:forbidigo // arch.ports.24: the lock's file is this account's own, on Unix alone
	turnAt(t, filepath.Join("/tmp", fmt.Sprintf("go-files-imagetest-%d.lock", uid)))
}

// turnAt is Turn, with the turn's file at path.
func turnAt(t testing.TB, path string) {
	t.Helper()
	from, waited := time.Now(), false
	giveBack, err := take(path, func() {
		waited = true
		t.Logf("another test has the turn at the disk images, by %s: this one waits", path)
	})
	if err != nil {
		t.Fatalf("the turn at the disk images: %v", err)
	}
	t.Cleanup(func() {
		if err := giveBack(); err != nil {
			t.Errorf("giving back the turn at the disk images: %v", err)
		}
	})
	if waited {
		t.Logf("the turn at the disk images came after %s", time.Since(from).Round(time.Millisecond))
	}
}

// take takes the lock on the file at path, which it makes where none is there, and answers what
// gives it back. Where another holds it, take calls waits and then waits for it. A file that is no
// more the one at path once its lock is held, as after a sweep of /tmp, locks nobody out, so take
// starts again on the one that is.
func take(path string, waits func()) (giveBack func() error, err error) {
	for {
		f, err := openTurn(path)
		if err != nil {
			return nil, err
		}
		err = flock(f, unix.LOCK_EX|unix.LOCK_NB)
		if errors.Is(err, unix.EWOULDBLOCK) {
			waits()
			err = flock(f, unix.LOCK_EX)
		}
		if err != nil {
			return nil, errors.Join(err, f.Close())
		}
		there, err := isAt(f, path)
		if there {
			// Unlocked before the close: a child between its fork and its exec shares f until the exec.
			return func() error { return errors.Join(flock(f, unix.LOCK_UN), f.Close()) }, nil
		}
		if err := errors.Join(err, f.Close()); err != nil {
			return nil, err
		}
	}
}

// openTurn opens the turn's file at path, made 0600 where none is there. /tmp is every account's, so
// it follows no link at the name, waits on no pipe there, and refuses all but a plain file of this
// account's with no second name. Nothing is ever written to it. os.OpenFile opens it close-on-exec, so
// no program a test starts, hdiutil and the image's helper that outlives it among them, holds the
// turn past the test (TestTheTurnsFileIsClosedInAProgramATestStarts).
func openTurn(path string) (*os.File, error) {
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE|unix.O_NOFOLLOW|unix.O_NONBLOCK, 0o600) //nolint:gosec // G304: the turn's own file
	if err != nil {
		return nil, fmt.Errorf("opening the turn's file: %w", err)
	}
	var st unix.Stat_t
	if err := unix.Fstat(int(f.Fd()), &st); err != nil {
		return nil, errors.Join(fmt.Errorf("fstat of %s: %w", path, err), f.Close())
	}
	uid := os.Geteuid() //nolint:forbidigo // arch.ports.24: whose file it is, on Unix alone
	if st.Mode&unix.S_IFMT != unix.S_IFREG || int(st.Uid) != uid || st.Nlink > 1 {
		return nil, errors.Join(fmt.Errorf("%s, of mode %#o, account %d and %d names, is not a plain file of account %d's with one name", path, st.Mode, st.Uid, st.Nlink, uid), f.Close())
	}
	return f, nil
}

// isAt reports whether f is the file at path. No file there is no error.
func isAt(f *os.File, path string) (bool, error) {
	var held, now unix.Stat_t
	if err := unix.Fstat(int(f.Fd()), &held); err != nil {
		return false, fmt.Errorf("fstat of %s: %w", path, err)
	}
	if err := unix.Lstat(path, &now); errors.Is(err, unix.ENOENT) {
		return false, nil
	} else if err != nil {
		return false, fmt.Errorf("lstat of %s: %w", path, err)
	}
	return held.Dev == now.Dev && held.Ino == now.Ino, nil
}

// flock is flock(2) on f, called again where a signal ended it.
func flock(f *os.File, how int) error {
	for {
		err := unix.Flock(int(f.Fd()), how) //nolint:forbidigo // register (path-lock): the tests' own turn, on a file openTurn checked and followed no link to; go-files' lock is a package under test, and imagetest imports none
		if errors.Is(err, unix.EINTR) {
			continue
		}
		if err != nil {
			return fmt.Errorf("flock of %s: %w", f.Name(), err)
		}
		return nil
	}
}
