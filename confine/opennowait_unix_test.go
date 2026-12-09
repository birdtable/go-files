//go:build unix

package confine

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/unix" //nolint:depguard // arch.ports.24: confine is the platform library that holds each system's calls, and its test makes a pipe and reads ENXIO by them
)

// OpenNoWait of a pipe never waits for its other end: at the name, and at the end of a link
// inside the root, it opens at once to be read, and a second pipe, unread, that no process ever
// opens, is refused at once (ENXIO) to be written with no reader. A regular file opened the same
// way reads as ever.
//
// What it costs when this fails: a pipe at a name the program reads, or swapped in there, hangs
// the open, and the program with it, for as long as the other end likes.
func TestOpenNoWaitNeverWaitsOnAPipe(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	for _, p := range []string{"pipe", "unread"} {
		if err := unix.Mkfifo(filepath.Join(dir, p), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "file"), []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	plantLink(t, "pipe", filepath.Join(dir, "link"))
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	noWait := func(name string, flag int) (*os.File, error) {
		return waited(t, "OpenNoWait", filepath.Join(dir, name), flag, func() (*os.File, error) { return OpenNoWait(root, name, flag, 0) })
	}

	for _, name := range []string{"pipe", "link"} {
		f, err := noWait(name, os.O_RDONLY)
		if err != nil {
			t.Errorf("OpenNoWait(%q) of a pipe to be read: %v, and want it open at once", name, err)
			continue
		}
		if info, err := f.Stat(); err != nil || info.Mode().Type() != os.ModeNamedPipe {
			t.Errorf("OpenNoWait(%q) opened %v (%v), and want the pipe", name, info, err)
		}
		_ = f.Close()
	}
	if f, err := noWait("unread", os.O_WRONLY); !errors.Is(err, unix.ENXIO) {
		if err == nil {
			_ = f.Close()
		}
		t.Errorf("OpenNoWait of a pipe with no reader to be written: %v, and want ENXIO at once", err)
	}
	f, err := noWait("file", os.O_RDONLY)
	if err != nil {
		t.Fatalf("OpenNoWait of a regular file: %v", err)
	}
	defer f.Close()
	if b, err := io.ReadAll(f); err != nil || string(b) != "old" {
		t.Errorf("OpenNoWait's regular file read %q (%v), and want %q", b, err, "old")
	}
}
