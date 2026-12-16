//go:build !darwin && !linux

package clone

import (
	"context"
	"errors"
	"fmt"
)

// tree has no clone to make on this system, and makes no dst.
func tree(context.Context, string, string) error {
	return fmt.Errorf("%w: %w", ErrNoClone, errors.ErrUnsupported)
}
