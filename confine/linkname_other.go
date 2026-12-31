//go:build !linux && !darwin && !freebsd && !windows

package confine

import (
	"errors"
	"fmt"
	"os"
)

// secondName refuses, and makes nothing, as link does.
func secondName(_ *os.Root, _, at string, _ func(string)) error {
	return madeErr(at, fmt.Errorf("this module makes no hard link from a folder held open on this system, and nothing was made: %w", errors.ErrUnsupported))
}
