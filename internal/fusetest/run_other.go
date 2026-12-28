//go:build !linux

package fusetest

import "testing"

// Able is false: off Linux Run mounts nothing.
func Able() bool { return false }

// Run skips the test: off Linux it mounts nothing. A word that is no option fails it, as on Linux.
func Run(t testing.TB, options string, _ func(dir string)) {
	t.Helper()
	if _, err := optionsOf(options); err != nil {
		t.Fatalf("%s: %v", who, err)
	}
	t.Skipf("%s mounts a FUSE file system on Linux alone", who)
}
