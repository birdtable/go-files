//go:build !linux && !darwin

package keep

import (
	"io/fs"
	"os"
)

// open makes nothing off Linux and macOS and holds no folder, so the Store keeps nothing: on
// Windows no stat gives a change time, and on another Unix no access list is read, so nothing
// says an entry is this account's alone.
func (*Store) open(string) (*os.Root, error) { return nil, nil } //nolint:nilnil // no folder is the Store that keeps nothing

// openEntry is never reached off Linux and macOS, where the Store holds no folder.
func (*Store) openEntry(string) (*os.File, error) { return nil, fs.ErrInvalid }

// trusted trusts nothing off Linux and macOS.
func (*Store) trusted(fs.FileInfo, bool) bool { return false }

// account is no account off Linux and macOS, where no entry's owner is checked.
func account() int { return -1 }

// unlisted is never reached off Linux and macOS, where the Store holds no folder: no list is read.
func unlisted(*os.File) bool { return false }
