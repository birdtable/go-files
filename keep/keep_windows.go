//go:build windows

package keep

import (
	"io/fs"
	"os"
)

// open makes nothing on Windows and holds no folder, so the Store keeps nothing.
func (*Store) open(string) (*os.Root, error) { return nil, nil } //nolint:nilnil // no folder is the Store that keeps nothing

// openEntry is never reached on Windows, where the Store holds no folder.
func (*Store) openEntry(string) (*os.File, error) { return nil, fs.ErrInvalid }

// trusted trusts nothing on Windows.
func (*Store) trusted(fs.FileInfo, bool) bool { return false }

// account is no account on Windows, where no entry's owner is checked.
func account() int { return -1 }
