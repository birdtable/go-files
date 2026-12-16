//go:build linux || darwin

package keep

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"syscall" //nolint:depguard // arch.ports.24: keep reads a Unix stat's owner and link count, and opens an entry without blocking or following a link, so a caller names no system call; go-files is the platform library that holds them

	"github.com/birdtable/go-files/trust"
)

// open makes folder where it is missing, refuses it where it is not a folder of this account's
// alone, and holds it open: the folder is looked at by its name, opened, and the folder opened must
// be the one looked at. A folder it makes that inherits an access list from the folder above is
// refused as any folder carrying one is: no list is taken off.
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
	s.root = root
	if held, ok := s.heldFolder(); !ok || !os.SameFile(look, held) {
		s.root = nil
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

// trusted is whether fi is this account's and could be no other's by its owner and mode: for the
// folder, a folder with no group or other bit, and for an entry, a regular file of mode 0600
// exactly with one name. These alone are not the test: an access list grants what they do not
// show, so a file held is trusted only where unlisted is true of it too.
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

// unlisted is whether f carries no access list of any kind, of any entries: a list that cannot be
// read is doubt.
func unlisted(f *os.File) bool {
	listed, err := trust.Listed(f)
	return err == nil && !listed
}
