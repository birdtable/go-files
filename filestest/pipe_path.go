//go:build unix && !(linux || netbsd || openbsd || solaris)

package filestest

import (
	"fmt"
	"os"
	"path/filepath"

	"golang.org/x/sys/unix" //nolint:depguard // arch.ports.24: filestest makes the pipe so a caller names no system call; go-files is the platform library that holds them
)

// mkfifoIn makes a named pipe at base, one name, in the folder dir, with perm less the umask, where
// golang.org/x/sys holds no mkfifoat: by the path dir was opened by, and then looked at from dir's
// handle, with no link followed, and from the path. A pipe not at base in dir, or another file
// there than at the path, was made elsewhere, as a folder on the way changed, and is refused. A
// name already at base, a link among them, is refused (EEXIST). A folder whose path is not
// absolute, as a root opened by a relative name gives, is refused before anything is made: a change
// of the working folder after the open would send that path to another place.
func mkfifoIn(dir *os.File, base string, perm uint32) error {
	if !filepath.IsAbs(dir.Name()) {
		return fmt.Errorf("the folder's path, %s, is not absolute, and this system makes the pipe by that path; open the root by an absolute path", dir.Name())
	}
	path := filepath.Join(dir.Name(), base)
	if err := unix.Mkfifo(path, perm); err != nil {
		return fmt.Errorf("mkfifo: %w", err)
	}
	conn, err := dir.SyscallConn()
	if err != nil {
		return fmt.Errorf("the folder's handle: %w", err)
	}
	var at, by unix.Stat_t
	var looked error
	if err := conn.Control(func(fd uintptr) { looked = unix.Fstatat(int(fd), base, &at, unix.AT_SYMLINK_NOFOLLOW) }); err != nil {
		return fmt.Errorf("the folder's handle: %w", err)
	}
	if looked != nil {
		return fmt.Errorf("the pipe made at %s is not in the folder opened through the root: %w", path, looked)
	}
	if err := unix.Lstat(path, &by); err != nil {
		return fmt.Errorf("the pipe made at %s: %w", path, err)
	}
	if at.Mode&unix.S_IFMT != unix.S_IFIFO || at.Dev != by.Dev || at.Ino != by.Ino {
		return fmt.Errorf("the pipe made at %s is not the one at %s in the folder opened through the root: a folder on the way changed", path, base)
	}
	return nil
}
