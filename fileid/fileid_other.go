//go:build !unix && !windows

package fileid

import (
	"errors"
	"fmt"
	"os"
)

// errNoSystem is Of's refusal on a system neither Unix nor Windows.
var errNoSystem = fmt.Errorf("no file identity is read on this system: %w", errors.ErrUnsupported)

// of refuses: no file identity is read on a system neither Unix nor Windows.
func of(*os.File) (ID, error) { return ID{}, errNoSystem }
