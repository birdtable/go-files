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
// Open's own call. The file is held from its open to the end, so from there its inode is no other
// file's, and the name made is looked at from the same folder and compared with the file held.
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
	step(stepLinked)
	made, _, err := lookHeld(dir, filepath.ToSlash(at), name)
	if err == nil && sameLook(made, want) {
		return nil
	}
	step(stepOther)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		err = fmt.Errorf("%w: the name made was gone when it was looked at, and what is there since is left", ErrChanged)
	case err != nil:
		err = fmt.Errorf("the name made could not be looked at, and is left there: %w", err)
	default:
		err = unmade(dir, at, made)
	}
	return notLinked(target, at, err)
}

// unmade removes the name at, which linkat gave made, a file put at the target once it was held, and
// answers why. It is removed only where a second look finds made there still.
func unmade(dir *os.File, at string, made fs.FileInfo) error {
	err := fmt.Errorf("%w: another file was put at the target before it was given the name", ErrChanged)
	now, _, lerr := lookHeld(dir, filepath.ToSlash(at), filepath.Base(at))
	switch {
	case errors.Is(lerr, fs.ErrNotExist):
		return err
	case lerr != nil:
		return errors.Join(err, fmt.Errorf("the name made could not be looked at again, and is left there: %w", lerr))
	case !sameLook(now, made):
		return fmt.Errorf("%w; the name holds a third file by now, which is left there", err)
	}
	if gone := unix.Unlinkat(int(dir.Fd()), filepath.Base(at), 0); gone != nil && !errors.Is(gone, fs.ErrNotExist) {
		return errors.Join(err, fmt.Errorf("the name made is left there: %w", gone))
	}
	return err
}

// holdTarget opens the regular file at target and holds it. It is looked at first, so that no pipe or
// device there is opened, and no link is followed. The hold starts at the open: until then the file
// looked at may be removed and its inode given to another, so the file held is judged to be a regular
// one too, and not by its inode alone.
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
	if err := plainTarget(held); err != nil {
		closeHeld(f)
		return nil, statInfo{}, err
	}
	return f, held, nil
}
