//go:build unix

package filestest_test

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"time"

	"golang.org/x/sys/unix" //nolint:depguard // arch.ports.24: the test opens the pipe with O_NONBLOCK, the open the pipe is made for; go-files is the platform library that holds the system calls

	"github.com/birdtable/go-files/filestest"
)

// readsAtOnce wants path a named pipe with the permission bits perm, which a read-only open with
// O_NONBLOCK opens, and a read of reads to its end, in ten seconds, as no process writes it.
func readsAtOnce(t *testing.T, path string, perm fs.FileMode) {
	t.Helper()
	fi, err := os.Lstat(path)
	if err != nil {
		t.Errorf("Lstat %s: %v", path, err)
		return
	}
	if fi.Mode()&fs.ModeNamedPipe == 0 || fi.Mode().Perm() != perm {
		t.Errorf("%s is %v, and want a named pipe, %v", path, fi.Mode(), perm)
	}
	done := make(chan error, 1)
	go func() {
		f, err := os.OpenFile(path, os.O_RDONLY|unix.O_NONBLOCK, 0)
		if err != nil {
			done <- err
			return
		}
		n, err := f.Read(make([]byte, 1))
		if err == nil || n != 0 {
			err = errors.Join(err, errors.New("it read bytes no process wrote"))
		} else if errors.Is(err, io.EOF) {
			err = nil
		}
		done <- errors.Join(err, f.Close())
	}()
	select {
	case err := <-done:
		if err != nil {
			t.Errorf("a read of %s with O_NONBLOCK: %v, and want its end at once", path, err)
		}
	case <-time.After(10 * time.Second):
		t.Errorf("a read of %s with O_NONBLOCK is still waiting after ten seconds", path)
	}
}

// Pipe makes a named pipe with perm's bits at the path, which a read with O_NONBLOCK opens and
// reads to its end at once, and fails the test, saying the path, where a name is already there.
//
// What it costs when this fails: a test of a read that must never wait on a pipe has no pipe, or
// one that waits, and proves nothing.
func TestPipeMakesANamedPipeThatAReadWithNoWaitOpensAtOnce(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "pipe")
	filestest.Pipe(t, path, 0o600)
	readsAtOnce(t, path, 0o600)

	r := (&recorder{TB: t}).run(func(r *recorder) { filestest.Pipe(r, path, 0o600) })
	r.end()
	if !r.failed || r.skipped || !r.says(path) {
		t.Errorf("Pipe at %s again: failed %v, skipped %v, said %q, and want the test failed saying the path", path, r.failed, r.skipped, r.said)
	}
}

// PipeIn makes a named pipe in the folder of its name opened through the root, at the root, in a
// folder and through a link to a folder that stays inside the root, which a read with O_NONBLOCK
// opens at once; it fails the test, saying the name, for a name already there, a link out of the
// root among them, and for a missing folder, and makes nothing at the link's target.
//
// What it costs when this fails: a test makes its pipe somewhere other than the name it gave, or
// a pipe made through a planted link lands outside the test's folder.
func TestPipeInMakesANamedPipeInTheFolderOfItsNameOpenedThroughTheRoot(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	dir := filepath.Join(base, "root")
	if err := os.MkdirAll(filepath.Join(dir, "sub"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("sub", filepath.Join(dir, "via")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join("..", "outside"), filepath.Join(dir, "planted")); err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = root.Close() })

	filestest.PipeIn(t, root, "top", 0o600)
	filestest.PipeIn(t, root, filepath.Join("sub", "pipe"), 0o600)
	filestest.PipeIn(t, root, filepath.Join("via", "linked"), 0o600)
	for _, name := range []string{"top", filepath.Join("sub", "pipe"), filepath.Join("sub", "linked")} {
		readsAtOnce(t, filepath.Join(dir, name), 0o600)
	}

	for _, name := range []string{"planted", "top", filepath.Join("missing", "pipe")} {
		r := (&recorder{TB: t}).run(func(r *recorder) { filestest.PipeIn(r, root, name, 0o600) })
		r.end()
		if !r.failed || r.skipped || !r.says(name) {
			t.Errorf("PipeIn(%q): failed %v, skipped %v, said %q, and want the test failed saying the name", name, r.failed, r.skipped, r.said)
		}
	}
	if _, err := os.Lstat(filepath.Join(base, "outside")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the target of the link out after PipeIn of it: %v, and want nothing there", err)
	}
}

// Files fails the test, saying the name, at a named pipe, and does not open it.
//
// What it costs when this fails: a test of a folder that holds a pipe waits on it for good, or takes
// from it what the program under test was to read.
func TestFilesDoesNotOpenAPipe(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	filestest.WriteFile(t, filepath.Join(dir, "a"), []byte("x"))
	filestest.Pipe(t, filepath.Join(dir, "planted"), 0o600)
	r := (&recorder{TB: t}).run(func(r *recorder) { filestest.Files(r, dir) })
	if !r.failed || !r.says(dir) || !r.says("planted") || !r.says(notOpened) {
		t.Errorf("Files of a folder with a pipe: failed %v, said %q, and want a failure saying the pipe %s", r.failed, r.said, notOpened)
	}
}
