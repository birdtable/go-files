//go:build linux || darwin || freebsd

package confine

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"golang.org/x/sys/unix" //nolint:depguard // arch.ports.24: confine is the platform library that holds each system's calls; linkat and fstatat are its
)

// secondName makes at a second name of the file at target by linkat, from at's folder opened by
// Open's own call. The file is held open from the look to the end, so its inode is no other file's,
// and the name made is looked at from the same folder.
func secondName(root *os.Root, target, at string, step func(string)) error {
	f, want, err := holdTarget(target, step)
	if err != nil {
		return notLinked(target, at, err)
	}
	defer closeHeld(f)
	dir, err := open(root, filepath.Dir(at), os.O_RDONLY|unix.O_DIRECTORY, 0, func(string) {})
	if err != nil {
		return err
	}
	defer closeHeld(dir)
	step(stepName)
	name := filepath.Base(at)
	err = unix.Linkat(unix.AT_FDCWD, target, int(dir.Fd()), name, 0)
	for errors.Is(err, unix.EINTR) {
		err = unix.Linkat(unix.AT_FDCWD, target, int(dir.Fd()), name, 0)
	}
	switch {
	case errors.Is(err, fs.ErrExist):
		return madeErr(at, err)
	case err != nil:
		return notLinked(target, at, err)
	}
	made, _, err := lookHeld(dir, filepath.ToSlash(at), name)
	switch {
	case err != nil:
		err = fmt.Errorf("the name made could not be looked at: %w", err)
	case sameLook(made, want):
		return nil
	default:
		err = fmt.Errorf("%w: another file was put at the target before it was given the name", ErrChanged)
	}
	step(stepOther)
	if now, _, lerr := lookHeld(dir, filepath.ToSlash(at), name); made != nil && lerr == nil && !sameLook(now, made) {
		return notLinked(target, at, fmt.Errorf("%w; the name holds a third file by now, which is left there", err))
	}
	if gone := unix.Unlinkat(int(dir.Fd()), name, 0); gone != nil && !errors.Is(gone, fs.ErrNotExist) {
		err = errors.Join(err, fmt.Errorf("the name made is left there: %w", gone))
	}
	return notLinked(target, at, err)
}

// holdTarget opens the regular file at target, which is looked at first, so no pipe or device is
// opened, and holds it to be the file looked at. No link at target is followed.
func holdTarget(target string, step func(string)) (*os.File, statInfo, error) {
	var was, now unix.Stat_t
	name := filepath.Base(target)
	if err := unix.Fstatat(unix.AT_FDCWD, target, &was, unix.AT_SYMLINK_NOFOLLOW); err != nil {
		return nil, statInfo{}, fmt.Errorf("look at the target: %w", err)
	}
	if err := plainTarget(statInfo{name, was}); err != nil {
		return nil, statInfo{}, err
	}
	step(stepTarget)
	fd, err := unix.Open(target, unix.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
	for errors.Is(err, unix.EINTR) {
		fd, err = unix.Open(target, unix.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
	}
	switch {
	case errors.Is(err, linkRefused):
		return nil, statInfo{}, fmt.Errorf("%w: a link was put at the target once it was looked at", ErrChanged)
	case err != nil:
		return nil, statInfo{}, fmt.Errorf("open the target: %w", err)
	}
	f := os.NewFile(uintptr(fd), target)
	if err := unix.Fstat(fd, &now); err != nil {
		closeHeld(f)
		return nil, statInfo{}, fmt.Errorf("look at the target held open: %w", err)
	}
	held := statInfo{name, now}
	if !sameLook(statInfo{name, was}, held) {
		closeHeld(f)
		return nil, statInfo{}, fmt.Errorf("%w: another file was put at the target once it was looked at", ErrChanged)
	}
	return f, held, nil
}
