//go:build linux || darwin || freebsd

package confine_test

import (
	"os"
	"testing"

	"golang.org/x/sys/unix"
)

// hardLinkOfLink makes at a hard link of the symbolic link link itself, by linkat with no follow
// flag, so at is the same file as link, a link to where link leads, in another folder. Where the
// system refuses it, or makes at a link of the target in place of one of the link, the test is
// skipped, naming why.
func hardLinkOfLink(t *testing.T, link, at string) {
	t.Helper()
	if err := unix.Linkat(unix.AT_FDCWD, link, unix.AT_FDCWD, at, 0); err != nil {
		t.Skipf("the system made no hard link of the link %s: %v", link, err)
	}
	was, err := os.Lstat(link)
	if err != nil {
		t.Fatal(err)
	}
	got, err := os.Lstat(at)
	if err != nil {
		t.Fatal(err)
	}
	if got.Mode()&os.ModeSymlink == 0 || !os.SameFile(was, got) {
		t.Skipf("linkat with no follow flag made %s %v, not a hard link of the link %s", at, got.Mode(), link)
	}
}
