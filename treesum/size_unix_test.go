//go:build unix

package treesum

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

// sparse leaves f as it is: a file on Linux's and macOS's volumes is sparse wherever it was never
// written.
func sparse(*testing.T, *os.File) {}

// What it costs when this fails: a FIFO in the tree, or a link to one outside it, is opened, and
// the walk waits on a writer that never comes.
func TestOnUnixAFIFOAndALinkToOneAreCountedAndNeverOpened(t *testing.T) {
	t.Parallel()
	dir, out := t.TempDir(), t.TempDir()
	for _, fifo := range []string{filepath.Join(dir, "fifo"), filepath.Join(out, "fifo")} {
		if err := syscall.Mkfifo(fifo, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(filepath.Join(out, "fifo"), filepath.Join(dir, "link")); err != nil {
		t.Fatal(err)
	}
	type answer struct {
		u   Usage
		err error
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	got := make(chan answer, 1)
	go func() {
		u, err := TreeSize(root, ".", 10)
		got <- answer{u, err}
	}()
	select {
	case a := <-got:
		if a.err != nil || a.u.Entries != 2 {
			t.Fatalf("TreeSize of a FIFO and a link to one = %+v, %v, and want 2 entries", a.u, a.err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("TreeSize of a FIFO and a link to one did not answer in 10 s: it waits on a FIFO it opened")
	}
}
