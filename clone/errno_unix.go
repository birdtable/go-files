//go:build darwin || linux

package clone

import (
	"errors"
	"fmt"

	"golang.org/x/sys/unix" //nolint:depguard // arch.ports.24: go-files is the platform library that holds the system calls; Tree names the errnos that say a file system cannot clone by it
)

// noClone gives err as ErrNoClone, wrapping its cause, where it is EXDEV, ENOTSUP or EOPNOTSUPP,
// and err as it is otherwise: these three alone mean the file system or the pair cannot clone.
func noClone(err error) error {
	for _, errno := range []unix.Errno{unix.EXDEV, unix.ENOTSUP, unix.EOPNOTSUPP} {
		if errors.Is(err, errno) {
			return fmt.Errorf("%w: %w", ErrNoClone, err)
		}
	}
	return err
}
