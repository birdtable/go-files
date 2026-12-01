//go:build unix

package nowait_test

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/birdtable/go-files/nowait"
)

// readWithin is Read's answer, or a test error once ten seconds pass with Read still going; then
// unblock is run, to end what Read waits on, and Read's answer is taken after it, or the test ends
// once ten seconds more pass without it.
func readWithin(t *testing.T, name string, limit int64, unblock func()) ([]byte, error) {
	t.Helper()
	type answer struct {
		b   []byte
		err error
	}
	done := make(chan answer, 1)
	go func() {
		b, err := nowait.Read(name, limit)
		done <- answer{b, err}
	}()
	select {
	case a := <-done:
		return a.b, a.err
	case <-time.After(10 * time.Second):
		t.Errorf("Read(%q) is still going after ten seconds", name)
	}
	unblock()
	select {
	case a := <-done:
		return a.b, a.err
	case <-time.After(10 * time.Second):
		t.Fatalf("Read(%q) is still going ten seconds after what it waits on was ended", name)
		return nil, nil
	}
}

// Read refuses a pipe, and a link to one, at once with ErrNotRegular, and reads nothing from it:
// the bytes a writer put in the pipe before are all still there after.
//
// What it costs when this fails: a pipe at a config's name hangs the program until a writer comes,
// or what the writer sends is taken for the file's bytes.
func TestReadRefusesAPipeAndALinkToOneAndReadsNothing(t *testing.T) {
	t.Parallel()
	for _, linked := range []bool{false, true} {
		dir := t.TempDir()
		pipe := filepath.Join(dir, "pipe")
		if err := syscall.Mkfifo(pipe, 0o600); err != nil {
			t.Fatal(err)
		}
		name := pipe
		if linked {
			name = filepath.Join(dir, "link")
			if err := os.Symlink("pipe", name); err != nil {
				t.Fatal(err)
			}
		}
		r, err := os.OpenFile(pipe, os.O_RDONLY|syscall.O_NONBLOCK, 0)
		if err != nil {
			t.Fatal(err)
		}
		defer r.Close()
		// The writer stays open while Read runs, so an open that waits for a writer has one, and a
		// read that waits for more is ended by closing it.
		w, err := os.OpenFile(pipe, os.O_WRONLY|syscall.O_NONBLOCK, 0)
		if err != nil {
			t.Fatal(err)
		}
		defer w.Close()
		if _, err := w.WriteString("held"); err != nil {
			t.Fatal(err)
		}

		got, err := readWithin(t, name, 64, func() { _ = w.Close() })
		if got != nil || !errors.Is(err, nowait.ErrNotRegular) {
			t.Errorf("Read(%q) of a pipe: %q, %v, and want nothing and ErrNotRegular", name, got, err)
		}
		// macOS does not poll a pipe, so it takes no deadline: there r, opened with O_NONBLOCK, reads
		// the held bytes at once, or answers EAGAIN where none are held, and never waits.
		if err := r.SetReadDeadline(time.Now().Add(10 * time.Second)); err != nil && !errors.Is(err, os.ErrNoDeadline) {
			t.Fatal(err)
		}
		b := make([]byte, 8)
		n, err := r.Read(b)
		if err != nil || string(b[:n]) != "held" {
			t.Errorf("the pipe at %q after Read holds %q (%v), and want %q, all of what was written", name, b[:n], err, "held")
		}
	}
}

// Read refuses a socket at the name by the open itself, with the system's own error and not
// ErrNotRegular, and reads nothing.
//
// What it costs when this fails: a socket is read as a file, or its refusal is said to be
// ErrNotRegular where the open refused it, so a caller that branches on ErrNotRegular takes it for
// another failure unknowingly.
func TestReadRefusesASocketAtTheOpen(t *testing.T) {
	t.Parallel()
	sock := filepath.Join(socketDir(t, "nr", "/sock"), "sock")
	fd, err := syscall.Socket(syscall.AF_UNIX, syscall.SOCK_STREAM, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = syscall.Close(fd) })
	if err := syscall.Bind(fd, &syscall.SockaddrUnix{Name: sock}); err != nil {
		t.Fatal(err)
	}
	if fi, err := os.Lstat(sock); err != nil || fi.Mode().Type() != os.ModeSocket {
		t.Fatalf("the socket is %v, %v", fi, err)
	}
	got, err := readWithin(t, sock, 64, func() {})
	if got != nil || err == nil || errors.Is(err, nowait.ErrNotRegular) {
		t.Errorf("Read of a socket: %q, %v, and want nothing and the open's own refusal, not ErrNotRegular", got, err)
	}
}

// Read follows a link, as Open does: a link at the last component and one at a folder on the way
// each answer the bytes of the file they lead to.
//
// What it costs when this fails: a config a dotfile tool keeps as a link is reported unreadable, and
// the program runs without it.
func TestReadFollowsALinkToAFile(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "real"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "real", "file"), []byte("held"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("real", filepath.Join(dir, "folder")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join("real", "file"), filepath.Join(dir, "last")); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{filepath.Join(dir, "last"), filepath.Join(dir, "folder", "file")} {
		if got, err := nowait.Read(p, 64); err != nil || string(got) != "held" {
			t.Errorf("Read(%q) through a link: %q, %v, and want %q", p, got, err, "held")
		}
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
