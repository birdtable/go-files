//go:build linux || darwin

package confine_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/birdtable/go-files/confine"
	"golang.org/x/sys/unix"
)

// hardLinkOfLink makes at a hard link of the symbolic link link itself, by linkat with no follow
// flag, so at is the same file as link, a link to where link leads, in another folder. Linux and
// macOS make one, as their CI jobs show; where the system refuses it, or makes at a link of the
// target in place of one of the link, the test fails, naming why.
func hardLinkOfLink(t *testing.T, link, at string) {
	t.Helper()
	if err := unix.Linkat(unix.AT_FDCWD, link, unix.AT_FDCWD, at, 0); err != nil {
		t.Fatalf("the system made no hard link of the link %s: %v", link, err)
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
		t.Fatalf("linkat with no follow flag made %s %v, not a hard link of the link %s", at, got.Mode(), link)
	}
}

// CopyTree refuses, matching ErrOutside, a link of src spelt through a hard link of a link on the
// way to src's Name, held in another folder outside src: it is the same file as the link on the
// way, but not in the folder that holds that one. It is built for Linux and macOS, which make a
// hard link of a link; on Windows a link to a folder is a folder, and a folder takes no hard link.
//
// What it costs when this fails: another account that may write a folder on src's file system
// hard-links a link on src's way there and picks, through it, the name a link of the copy is made to.
func TestCopyTreeRefusesAHardLinkOfALinkOnTheWayToSrcInAnotherFolder(t *testing.T) {
	t.Parallel()
	from := srcTree(t, "real/f.txt")
	base := t.TempDir()
	if err := confine.LinkFolder(rootOf(t, base), from, "via"); err != nil {
		t.Fatal(err)
	}
	pub := t.TempDir()
	hardLinkOfLink(t, filepath.Join(base, "via"), filepath.Join(pub, "hop"))
	if err := confine.LinkFolder(rootOf(t, from), filepath.Join(pub, "hop", "real"), "abs"); err != nil {
		t.Fatal(err)
	}
	copyRefused(t, confine.CopyTree(rootOf(t, t.TempDir()), rootOf(t, filepath.Join(base, "via"))), confine.ErrOutside, "abs")
}
