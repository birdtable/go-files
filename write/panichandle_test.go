package write

import (
	"crypto/sha256"
	"errors"
	"os"
	"path/filepath"
	"runtime/debug"
	"testing"
)

// A panic beneath a call that opens a folder or a file leaves no handle open as it goes on: a
// reader's through FileFromIn and FileFrom, a Check's through PutBack and PutBackIn, and one at a
// step through Keep, KeepIn and Swap. Each row first sees the panic go on, then counts what is
// left open. The collector is off while it runs, so a handle left for a finalizer to close counts
// as left.
//
// What it costs when this fails: a server that recovers each request's panic keeps a handle on the
// folder, or on the file it read, for each call that panics, till a collection; on Windows nothing
// can remove that folder meanwhile, as t.TempDir's cleanup found on windows-latest and
// windows-11-arm.
func TestAPanicBeneathACallLeavesNoHandleOpen(t *testing.T) { //nolint:paralleltest // serial: counts the process's open descriptors, and turns the garbage collector off
	defer debug.SetGCPercent(debug.SetGCPercent(-1))
	boom := errors.New("the callback panicked")
	at := func(step string) Option {
		return stepWith(func(s string) {
			if s == step {
				panic(boom)
			}
		})
	}
	checks := Check(func(*os.File) error { panic(boom) })
	now := sha256.Sum256([]byte("now"))
	reader := func() *panicking { return &panicking{chunked{n: 96 << 10, size: 4093}, boom} }
	in := func(t *testing.T, dir string, f func(r *os.Root) error) error {
		t.Helper()
		r, err := os.OpenRoot(dir)
		if err != nil {
			t.Fatal(err)
		}
		defer r.Close()
		return f(r)
	}
	for row, call := range map[string]func(t *testing.T, dir string) error{
		"FileFromIn, a reader": func(t *testing.T, dir string) error {
			t.Helper()
			return in(t, dir, func(r *os.Root) error { return FileFromIn(r, "now", reader()) })
		},
		"FileFrom, a reader": func(_ *testing.T, dir string) error {
			return FileFrom(filepath.Join(dir, "now"), reader())
		},
		"Keep, a step": func(_ *testing.T, dir string) error {
			_, err := Keep(filepath.Join(dir, "now"), dir, "copy", at("copying"))
			return err
		},
		"KeepIn, a step": func(t *testing.T, dir string) error {
			t.Helper()
			return in(t, dir, func(r *os.Root) error { return KeepIn(r, "now", r, "copy", at("copying")) })
		},
		"PutBack, a Check": func(_ *testing.T, dir string) error {
			return PutBack(filepath.Join(dir, "kept"), filepath.Join(dir, "now"), now, checks)
		},
		"PutBackIn, a Check": func(t *testing.T, dir string) error {
			t.Helper()
			return in(t, dir, func(r *os.Root) error { return PutBackIn(r, "kept", r, "now", now, checks) })
		},
		"Swap, a step": func(_ *testing.T, dir string) error {
			return Swap(filepath.Join(dir, "now"), filepath.Join(dir, "kept"), filepath.Join(dir, "aside"), at("told"))
		},
	} {
		dir := t.TempDir()
		put0(t, filepath.Join(dir, "now"), "now")
		put0(t, filepath.Join(dir, "kept"), "kept")
		// One write first, so what a process opens once and keeps (the poller) is open before the count.
		if err := File(filepath.Join(dir, "first"), []byte("first")); err != nil {
			t.Fatal(err)
		}
		var p any
		n := leftOpen(t, dir, func() { p, _ = recovered(func() error { return call(t, dir) }) })
		if pe, _ := p.(error); !errors.Is(pe, boom) {
			t.Errorf("%s: panicked with %v, and want the callback's panic to go on", row, p)
		}
		if n != 0 {
			t.Errorf("%s: a panic beneath left %d handles open, and want none", row, n)
		}
	}
}
