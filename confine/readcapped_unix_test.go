//go:build unix

package confine_test

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"golang.org/x/sys/unix"

	"github.com/birdtable/go-files/confine"
)

// What it costs when this fails: a pipe a hostile process left in the repository holds the read
// until a writer comes, so a program reading its files hangs, or reads what the writer sends as the
// file's bytes.
func TestReadCappedRefusesAPipeWithoutWaiting(t *testing.T) {
	t.Parallel()
	in := t.TempDir()
	if err := unix.Mkfifo(filepath.Join(in, "pipe"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := confine.ReadCapped(openRoot(t, in), "pipe", 64)
	if got != nil || !errors.Is(err, confine.ErrNotRegular) {
		t.Errorf("a pipe: %q, %v, and want nothing and ErrNotRegular", got, err)
	}
}

// What it costs when this fails: a socket in the repository is read as a file, or its refusal is
// said to be ErrNotRegular where the open itself refuses it, so a caller that branches on
// ErrNotRegular takes it for another failure unknowingly.
func TestReadCappedRefusesASocketAtTheOpen(t *testing.T) {
	t.Parallel()
	in := socketDir(t, "rc", "/sock")
	fd, err := syscall.Socket(syscall.AF_UNIX, syscall.SOCK_STREAM, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = syscall.Close(fd) })
	if err := syscall.Bind(fd, &syscall.SockaddrUnix{Name: filepath.Join(in, "sock")}); err != nil {
		t.Fatal(err)
	}
	if fi, err := os.Lstat(filepath.Join(in, "sock")); err != nil || fi.Mode().Type() != os.ModeSocket {
		t.Fatalf("the socket is %v, %v", fi, err)
	}
	got, err := confine.ReadCapped(openRoot(t, in), "sock", 64)
	if got != nil || err == nil || errors.Is(err, confine.ErrNotRegular) {
		t.Errorf("a socket: %q, %v, and want nothing and the open's own refusal, not ErrNotRegular", got, err)
	}
}

// socketDir is a folder of the test's own, removed at its end, for a socket whose name is the
// folder and then tail. A socket's name is held to sun_path, 104 bytes with its NUL on macOS and the
// BSDs and 108 on Linux, which a long TMPDIR runs past, so the folder is below os.TempDir() where
// the name fits there, and else below the system's /tmp. Where neither fits, the test fails, saying
// the lengths it measured.
func socketDir(t *testing.T, prefix, tail string) string {
	t.Helper()
	room := len(syscall.RawSockaddrUnix{}.Path) - 1
	tmp, err := filepath.EvalSymlinks("/tmp")
	if err != nil {
		t.Fatal(err)
	}
	var said []string
	for _, under := range []string{os.TempDir(), tmp} {
		dir, err := os.MkdirTemp(under, prefix)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.RemoveAll(dir) })
		n := len(dir) + len(tail)
		if n <= room {
			return dir
		}
		said = append(said, fmt.Sprintf("%s%s is %d bytes", dir, tail, n))
	}
	t.Fatalf("no folder fits a socket's name in its %d bytes: %s", room, strings.Join(said, "; "))
	return ""
}
