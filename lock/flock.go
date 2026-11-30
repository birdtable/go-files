//go:build darwin || dragonfly || freebsd || illumos || linux || netbsd || openbsd

// The systems above are those that lock by flock(2). On aix and solaris the
// one lock is fcntl's, which a second open of the file in the same process
// wins and its close drops, so lock builds there no more than it did.

package lock

import (
	"errors"
	"os"
	"syscall"
)

// tryLock takes flock(2) on f, the file openLock or probe opened and checked: exclusive, or shared
// where shared is set, as a probe takes it. It is false while another holds a lock that keeps
// this one out.
func tryLock(f *os.File, shared bool) (bool, error) {
	how := syscall.LOCK_EX
	if shared {
		how = syscall.LOCK_SH
	}
	err := syscall.Flock(int(f.Fd()), how|syscall.LOCK_NB)
	if errors.Is(err, syscall.EWOULDBLOCK) {
		return false, nil
	}
	return err == nil, err
}

// unlock drops f's flock before the close, so a fork on its way to exec that
// shares f does not keep it.
func unlock(f *os.File) error { return syscall.Flock(int(f.Fd()), syscall.LOCK_UN) }
