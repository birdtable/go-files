//go:build unix

package appdirs

import (
	"os"
	"path/filepath"
	"strconv"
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
