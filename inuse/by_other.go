//go:build !windows

package inuse

import "errors"

// by is refused: no system but Windows has Restart Manager.
func by(string) ([]Program, error) { return nil, errors.ErrUnsupported }
