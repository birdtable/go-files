//go:build !windows

package nowait

import "os"

// openRead opens name for Read by Open, read-only, with O_NOCTTY on Unix.
func openRead(name string) (*os.File, error) { return Open(name, os.O_RDONLY|noTerminal, 0) }
