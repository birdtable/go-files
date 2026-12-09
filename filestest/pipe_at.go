//go:build linux || netbsd || openbsd || solaris

package filestest

import (
	"fmt"
	"os"

	"golang.org/x/sys/unix" //nolint:depguard // arch.ports.24: filestest makes the pipe so a caller names no system call; go-files is the platform library that holds them
)

// mkfifoIn makes a named pipe at base, one name, in the folder dir, at dir's handle by mkfifoat,
// with perm less the umask. A name already at base, a link among them, is refused (EEXIST).
func mkfifoIn(dir *os.File, base string, perm uint32) error {
	conn, err := dir.SyscallConn()
	if err != nil {
		return fmt.Errorf("the folder's handle: %w", err)
	}
	var made error
	if err := conn.Control(func(fd uintptr) { made = unix.Mkfifoat(int(fd), base, perm) }); err != nil {
		return fmt.Errorf("the folder's handle: %w", err)
	}
	if made != nil {
		return fmt.Errorf("mkfifoat: %w", made)
	}
	return nil
}
