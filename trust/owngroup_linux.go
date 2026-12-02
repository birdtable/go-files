package trust

import (
	"context"
	"os"
	"path/filepath"
)

// ownGroup reads the records under /etc for the effective user ID.
func ownGroup() (uint32, bool, error) { return ownGroupAt("/etc", uint32(os.Geteuid())) } //nolint:gosec // G115: uid_t is 32 bits on Linux

// ownGroupAt is ownGroup over the records in the folder etc, for the account uid.
func ownGroupAt(etc string, uid uint32) (uint32, bool, error) {
	return ownGroupOf(uid, readIn(etc))
}

// readIn reads the names ownGroupOf asks for in the folder etc.
func readIn(etc string) func(string) ([]byte, error) {
	return func(name string) ([]byte, error) { return os.ReadFile(filepath.Join(etc, name)) } //nolint:gosec // G304: the four names ownGroupOf asks for, in /etc or a test's folder
}

// ownGroupContext reads the records under /etc and systemd's userdb under / for the effective user
// ID, trusting root alone for every folder, socket and peer on the way.
func ownGroupContext(ctx context.Context) (uint32, bool, error) {
	h := newUserdbHost("/", Who{RootOnly: true}, func(uid uint32) bool { return uid == 0 })
	return ownGroupContextAt(ctx, h, uint32(os.Geteuid())) //nolint:gosec // G115: uid_t is 32 bits on Linux
}

// ownGroupContextAt is ownGroupContext over the records below h's root, for the account uid.
func ownGroupContextAt(ctx context.Context, h userdbHost, uid uint32) (uint32, bool, error) {
	return ownGroupWith(uid, readIn(filepath.Join(h.root, "etc")), func(files union) (union, bool) {
		return readUserdb(ctx, h, uid, files)
	})
}
