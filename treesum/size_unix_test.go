//go:build unix

package treesum

import (
	"errors"
	"os"
	"path/filepath"
	"sync/atomic"
	"syscall"
	"testing"
)

// sparse leaves f as it is: a file on Linux's and macOS's volumes is sparse wherever it was never
// written.
func sparse(*testing.T, *os.File) {}

// fifoCalls is how many times TreeSize walks the tree of FIFOs while a writer tries them.
const fifoCalls = 2000

// What it costs when this fails: a FIFO in the tree, or a link to one outside it, is opened, and
// the walk waits on a writer that never comes.
func TestOnUnixAFIFOAndALinkToOneAreCountedAndNeverOpened(t *testing.T) {
	t.Parallel()
	dir, out := t.TempDir(), t.TempDir()
	fifos := []string{filepath.Join(dir, "fifo"), filepath.Join(out, "fifo")}
	for _, fifo := range fifos {
		if err := syscall.Mkfifo(fifo, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(fifos[1], filepath.Join(dir, "link")); err != nil {
		t.Fatal(err)
	}
	// write is a writer's open of fifo that does not wait, as a waiting writer's open tries it again
	// and again: it is ENXIO while no reader holds the FIFO open, a reader waiting in its own open
	// among them, and opens once one does, which lets that reader's open through.
	write := func(fifo string) (bool, error) {
		fd, err := syscall.Open(fifo, syscall.O_WRONLY|syscall.O_NONBLOCK|syscall.O_CLOEXEC, 0)
		if errors.Is(err, syscall.ENXIO) {
			return false, nil
		}
		if err != nil {
			return false, err
		}
		return true, syscall.Close(fd)
	}
	r, err := syscall.Open(fifos[0], syscall.O_RDONLY|syscall.O_NONBLOCK|syscall.O_CLOEXEC, 0)
	if err != nil {
		t.Fatal(err)
	}
	through, err := write(fifos[0])
	if err := errors.Join(err, syscall.Close(r)); err != nil || !through {
		t.Fatalf("the control: a writer while a reader holds the FIFO: through %v, %v, and want it through, or this test shows nothing", through, err)
	}
	if through, err := write(fifos[0]); err != nil || through {
		t.Fatalf("the control: a writer with no reader: through %v, %v, and want ENXIO, or this test shows nothing", through, err)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	var stop atomic.Bool
	var tries, found atomic.Int64
	wrote := make(chan error, 1)
	go func() {
		for !stop.Load() {
			for _, fifo := range fifos {
				through, err := write(fifo)
				if err != nil {
					wrote <- err
					return
				}
				if through {
					found.Add(1)
				}
				tries.Add(1)
			}
		}
		wrote <- nil
	}()
	wrong := 0
	for range fifoCalls {
		if u, err := TreeSize(root, ".", 10); err != nil || u.Entries != 2 {
			if wrong++; wrong == 1 {
				t.Errorf("TreeSize of a FIFO and a link to one = %+v, %v, and want 2 entries", u, err)
			}
		}
	}
	stop.Store(true)
	if err := <-wrote; err != nil {
		t.Fatal(err)
	}
	if wrong != 0 {
		t.Errorf("TreeSize was wrong %d times of %d", wrong, fifoCalls)
	}
	if n := found.Load(); n != 0 || tries.Load() == 0 {
		t.Errorf("a writer of the FIFOs found a reader %d times in %d tries while TreeSize walked them %d times, and want none in at least one: TreeSize opened a FIFO, and waited on its writer", n, tries.Load(), fifoCalls)
	}
}
