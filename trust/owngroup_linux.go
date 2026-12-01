package trust

import (
	"os"
	"path/filepath"
)

// ownGroup reads the records under /etc for the effective user ID.
func ownGroup() (uint32, bool, error) { return ownGroupAt("/etc", uint32(os.Geteuid())) } //nolint:gosec // G115: uid_t is 32 bits on Linux

// ownGroupAt is ownGroup over the records in the folder etc, for the account uid.
func ownGroupAt(etc string, uid uint32) (uint32, bool, error) {
	return ownGroupOf(uid, func(name string) ([]byte, error) { return os.ReadFile(filepath.Join(etc, name)) }) //nolint:gosec // G304: the three names ownGroupOf asks for, in /etc or a test's folder
}
