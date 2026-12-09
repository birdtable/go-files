//go:build unix

package filestest

import (
	"fmt"

	"golang.org/x/sys/unix" //nolint:depguard // arch.ports.24: filestest makes the pipe so a caller names no system call; go-files is the platform library that holds them
)

// noPipes is why the system makes no named pipe in a folder, or "" where it makes one, as every
// Unix does.
const noPipes = ""

// mkfifo makes a named pipe at path with perm less the umask.
func mkfifo(path string, perm uint32) error {
	if err := unix.Mkfifo(path, perm); err != nil {
		return fmt.Errorf("mkfifo: %w", err)
	}
	return nil
}
