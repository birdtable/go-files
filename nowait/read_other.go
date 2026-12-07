//go:build !windows

package nowait

import "os"

// openRead opens name for Read by Open with flag, Read's: read-only, with O_NOCTTY on Unix.
func openRead(name string, flag int) (*os.File, error) { return Open(name, flag, 0) }
