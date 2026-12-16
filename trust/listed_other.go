//go:build !linux && !darwin

package trust

import (
	"errors"
	"os"
)

// listedFile is Listed where no list is read: false and errors.ErrUnsupported.
func listedFile(*os.File) (bool, error) { return false, errors.ErrUnsupported }
