//go:build unix

package keep

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"syscall" //nolint:depguard // arch.ports.24: keep reads a Unix stat's owner and link count, and opens an entry without blocking or following a link, so a caller names no system call; go-files is the platform library that holds them
)

// open makes folder where it is missing, refuses it where it is not a folder of this account's
// alone, and holds it open: the folder is looked at by its name, opened, and the folder opened must
// be the one looked at.
func (s *Store) open(folder string) (*os.Root, error) {
	look, err := os.Lstat(folder)
	if errors.Is(err, fs.ErrNotExist) {
		if err := os.MkdirAll(folder, 0o700); err != nil {
			return nil, fmt.Errorf("making the folder: %w", err)
		}
		look, err = os.Lstat(folder)
	}
	if err != nil {
		return nil, fmt.Errorf("looking at the folder: %w", err)
	}
	if !look.IsDir() {
		return nil, ErrNotTrusted
	}
	root, err := os.OpenRoot(folder)
	if err != nil {
		return nil, fmt.Errorf("opening the folder: %w", err)
	}
	held, err := root.Stat(".")
	if err != nil || !os.SameFile(look, held) || !s.trusted(s.stat(".", held), true) {
		root.Close() //nolint:errcheck,gosec // refused: the folder was only read
		return nil, ErrNotTrusted
	}
	return root, nil
}

// openEntry opens name to read, beneath the folder, without following a link at it or waiting on a
// pipe or device put there.
func (s *Store) openEntry(name string) (*os.File, error) {
	f, err := s.root.OpenFile(name, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, fmt.Errorf("opening an entry: %w", err)
	}
	return f, nil
}

// account is the account entries and the folder must be: the effective user id.
func account() int {
	return os.Geteuid() //nolint:forbidigo // arch.ports.24: keep is the platform library that checks an entry's owner, on Unix alone, against the account that runs it
}

// trusted is whether fi is this account's and could be no other's: for the folder, a folder with
// no group or other bit, and for an entry, a regular file of mode 0600 exactly with one name.
func (s *Store) trusted(fi fs.FileInfo, folder bool) bool {
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok || int64(st.Uid) != int64(s.uid) {
		return false
	}
	if folder {
		return fi.IsDir() && fi.Mode().Perm()&0o077 == 0
	}
	return fi.Mode() == 0o600 && st.Nlink == 1
}
