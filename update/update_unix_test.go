//go:build unix

package update_test

import (
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/birdtable/go-files/nowait"
	"github.com/birdtable/go-files/update"
)

// A pipe at the path, with no writer, is refused at once with nowait's ErrNotRegular, never
// waited on, change is not called, and the pipe is left as it is.
//
// What it costs when this fails: a program that meets a pipe at its file's name waits for ever
// while it holds the lock, and every other run of it waits behind it.
func TestAPipeAtThePathIsRefusedAtOnce(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "list.json")
	if err := syscall.Mkfifo(path, 0o600); err != nil {
		t.Fatal(err)
	}
	called := false
	wrote, err := update.JSON(t.Context(), path, func(*list) (bool, error) {
		called = true
		return true, nil
	})
	if wrote || called || !errors.Is(err, nowait.ErrNotRegular) {
		t.Fatalf("%v, change called %v, %v, and want false, no call and ErrNotRegular", wrote, called, err)
	}
	if fi, err := os.Lstat(path); err != nil || fi.Mode()&os.ModeNamedPipe == 0 {
		t.Fatalf("the pipe is not left as it was: %v, %v", fi, err)
	}
}
