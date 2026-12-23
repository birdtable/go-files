//go:build unix

package appdirs

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"syscall" //nolint:depguard // arch.ports.24: go-files is the platform library that holds the system calls; ShortTemp reads the length a socket's path may have, and names ENAMETOOLONG, so a caller need not

	"github.com/birdtable/go-files/trust"
)

// tempName is the folder of app under the system's temp folder, named for this account.
func tempName(app string) string { return app + "-" + strconv.Itoa(os.Geteuid()) }

// realPath is p with every link on its way resolved.
func realPath(p string) (string, error) { return filepath.EvalSymlinks(p) }

// newFolder makes the temp folder dir, 0700 less the umask, which narrows it alone; trust judges it.
func newFolder(dir string, _ bool) error { return os.Mkdir(dir, 0o700) }

// systemTemps is the system's temp folders for TempRoots. macOS makes each account's own below
// /var/folders; both spellings are here, so neither hangs on /var resolving.
func systemTemps() []string {
	dirs := []string{"/tmp", "/var/tmp"}
	if thisKind == darwinKind {
		dirs = append(dirs, "/var/folders", "/private/var/folders")
	}
	return dirs
}

// spellings is the clean path dir as written, and with its links resolved where they do.
func spellings(dir string) []string {
	if real, err := realPath(dir); err == nil {
		return []string{dir, real}
	}
	return []string{dir}
}

// sameText is whether two clean paths are one, by their text.
func sameText(a, b string) bool { return a == b }

// socketPath is the most bytes of a path a Unix socket's address holds on this system, its NUL left
// out: a fact of the system, read from the address itself.
const socketPath = len(syscall.RawSockaddrUnix{}.Path) - 1

// shortDir is ShortTemp's folder name, not yet made: the one under os.TempDir where room bytes more
// fit below it, else the one under /tmp where they fit there. Its length alone passes the first
// over.
func shortDir(name string, room int, w trust.Who) (string, error) {
	first, err := tempDir(os.TempDir(), name, w)
	if err != nil || fits(first, room) {
		return first, err
	}
	second, err := tempDir("/tmp", name, w)
	if err != nil || fits(second, room) {
		return second, err
	}
	return "", fmt.Errorf("%s is %d bytes and %s is %d, and a Unix socket's path below either, a separator and %d bytes more, is held to %d: %w",
		first, len(first), second, len(second), room, socketPath, syscall.ENAMETOOLONG)
}

// fits is whether a path of room bytes more, below dir and past one separator, fits a Unix socket's
// address. The room is compared alone, so no sum of it runs over.
func fits(dir string, room int) bool { return room <= socketPath-len(dir)-1 }
