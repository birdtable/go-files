//go:build darwin || dragonfly || freebsd || illumos || linux || netbsd || openbsd

package imagetest

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"golang.org/x/sys/unix" //nolint:depguard // arch.ports.24: the test tries the turn's flock, makes a pipe and reads a descriptor's flags; go-files is the platform library that holds the system calls

	"github.com/birdtable/go-files/internal/childtest"
)

// turnArg, before a turn's file, the last of a test binary's arguments, starts it as the other
// process of TestATurnIsOneTestsAcrossProcessesAndFreeOnceItsHolderDies.
const turnArg = "imagetest-turn"

// hasTurn is the line that process says once it has the turn.
const hasTurn = "has the turn"

// turnHeld reports whether some open file holds the lock on the turn's file at path.
func turnHeld(t *testing.T, path string) bool {
	t.Helper()
	f, err := openTurn(path)
	if err != nil {
		t.Fatal(err)
	}
	err = flock(f, unix.LOCK_EX|unix.LOCK_NB)
	held := errors.Is(err, unix.EWOULDBLOCK)
	if err == nil {
		err = flock(f, unix.LOCK_UN)
	}
	if err != nil && !held {
		t.Error(err)
	}
	if err := f.Close(); err != nil {
		t.Error(err)
	}
	return held
}

// This test binary, started again, takes the turn as a test does and keeps it. While it lives, the
// turn is held, and a second taker in this process waits; once it is killed, with no cleanup run, the
// second taker has the turn.
//
// What it costs when this fails: two packages' test binaries attach their images at once again, and
// a hosted Mac's file system slows for both until makes and detaches fail busy
// (go-files' run 51147468255); or a test binary that panics or is killed leaves the turn taken, and
// every image test on that Mac waits until go test's limit.
func TestATurnIsOneTestsAcrossProcessesAndFreeOnceItsHolderDies(t *testing.T) {
	t.Parallel()
	if a := os.Args; len(a) > 2 && a[len(a)-2] == turnArg {
		turnAt(t, a[len(a)-1])
		fmt.Fprintln(os.Stdout, hasTurn) //nolint:forbidigo // the helper tells the test on its stdout, which the test reads
		_, _ = io.Copy(io.Discard, os.Stdin)
		return
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "turn")
	holder := exec.CommandContext(t.Context(), exe, "-test.run=^TestATurnIsOneTestsAcrossProcessesAndFreeOnceItsHolderDies$", "-test.count=1", "--", turnArg, path) //nolint:gosec // G204: this test binary again, with the test's own arguments
	childtest.Mark(t, holder)
	// Held open and never written: the holder reads it until it is killed.
	if _, err := holder.StdinPipe(); err != nil {
		t.Fatal(err)
	}
	out, err := holder.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := holder.Start(); err != nil {
		t.Fatal(err)
	}
	var killed atomic.Bool
	kill := sync.OnceFunc(func() {
		killed.Store(true)
		_ = holder.Process.Kill()
		_ = holder.Wait()
	})
	t.Cleanup(kill)
	var said []string
	for lines := bufio.NewScanner(out); len(said) == 0 || said[len(said)-1] != hasTurn; said = append(said, lines.Text()) {
		if !lines.Scan() {
			t.Fatalf("the other process ended before it had the turn (%v), and said:\n%s", lines.Err(), strings.Join(said, "\n"))
		}
	}
	if !turnHeld(t, path) {
		t.Fatal("another process has the turn, and its file is not locked")
	}

	type taken struct {
		giveBack func() error
		err      error
		early    bool // had before the holder was killed
	}
	waits, second := make(chan struct{}), make(chan taken, 1)
	go func() {
		giveBack, err := take(path, sync.OnceFunc(func() { close(waits) }))
		second <- taken{giveBack, err, !killed.Load()}
	}()
	select {
	case <-waits:
	case got := <-second:
		t.Fatalf("a second taker did not wait for the turn another process has: %v", got.err)
	}
	kill()
	got := <-second // where the turn never comes, go test's limit ends this, and its stacks show the flock
	if got.err != nil {
		t.Fatalf("the turn, once its holder was killed: %v", got.err)
	}
	if got.early {
		t.Error("a second taker had the turn before its holder was killed")
	}
	if err := got.giveBack(); err != nil {
		t.Error(err)
	}
}

// The turn's file is removed while a second taker waits for it, as a sweep of /tmp may do. That
// taker then has the turn on the file now at the name, which the next taker opens.
//
// What it costs when this fails: the waiter has a lock on a file no other test can open, the next
// test locks a new one, and two tests have their images at once.
func TestATakerWhoseFileIsRemovedAsItWaitsHasTheTurnOnTheOneNowThere(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "turn")
	first, err := take(path, func() { t.Error("the first taker waits, and nobody has the turn") })
	if err != nil {
		t.Fatal(err)
	}
	type taken struct {
		giveBack func() error
		err      error
	}
	removed, second := make(chan error, 1), make(chan taken, 1)
	go func() {
		giveBack, err := take(path, func() { removed <- os.Remove(path) })
		second <- taken{giveBack, err}
	}()
	select {
	case err := <-removed:
		if err != nil {
			t.Error(err)
		}
	case got := <-second:
		t.Fatalf("a second taker did not wait for the first's turn: %v", got.err)
	}
	if err := first(); err != nil {
		t.Error(err)
	}
	got := <-second
	if got.err != nil {
		t.Fatal(got.err)
	}
	if !turnHeld(t, path) {
		t.Error("the second taker has the turn, and the file now at its name is not locked")
	}
	if err := got.giveBack(); err != nil {
		t.Error(err)
	}
}

// A test's turn is held while its later cleanups run, as an image's Detach is one, and is free once
// the test has ended, for the next test of the same process too.
//
// What it costs when this fails: the next test makes its image while this one's is still being taken
// off, or no test after the first ever has the turn.
func TestATurnIsGivenBackAfterTheCleanupsRegisteredAfterIt(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "turn")
	for _, name := range []string{"first", "next"} {
		one := &ending{TB: t}
		turnAt(one, path)
		one.Cleanup(func() {
			if !turnHeld(t, path) {
				t.Errorf("the %s test's turn is given back before a cleanup registered after it has run", name)
			}
		})
		if !turnHeld(t, path) {
			t.Errorf("the %s test has the turn, and its file is not locked", name)
		}
		for _, fn := range slices.Backward(one.cleanups) {
			fn()
		}
		if turnHeld(t, path) {
			t.Fatalf("the turn is still taken once the %s test has ended", name)
		}
	}
}

// ending is a test's TB that keeps its cleanups, which the test runs, last registered first, where
// the test it stands for ends.
type ending struct {
	testing.TB
	cleanups []func()
}

func (e *ending) Cleanup(fn func()) { e.cleanups = append(e.cleanups, fn) }

// What it costs when this fails: /tmp is every account's, and another account's link, pipe or folder
// at the turn's name has a test lock, or make, a file of the link's choosing, or hangs it.
func TestAnythingButAPlainFileOfOneNameAtTheTurnsNameIsRefused(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name  string
		plant func(path, other string) error
	}{
		{"a link to a file", func(path, other string) error {
			return errors.Join(os.WriteFile(other, nil, 0o600), os.Symlink(other, path))
		}},
		{"a link to nothing", func(path, other string) error { return os.Symlink(other, path) }},
		{"a second name of a file", func(path, other string) error {
			return errors.Join(os.WriteFile(other, nil, 0o600), os.Link(other, path))
		}},
		{"a pipe", func(path, _ string) error { return unix.Mkfifo(path, 0o600) }},
		{"a folder", func(path, _ string) error { return os.Mkdir(path, 0o700) }},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			d := t.TempDir()
			path, other := filepath.Join(d, "turn"), filepath.Join(d, "other")
			if err := c.plant(path, other); err != nil {
				t.Fatal(err)
			}
			giveBack, err := take(path, func() { t.Error("the turn is waited for") })
			if err == nil {
				t.Errorf("the turn was taken by %s, and want it refused (%v)", c.name, giveBack())
			}
			if _, err := os.Lstat(other); c.name == "a link to nothing" && !errors.Is(err, os.ErrNotExist) {
				t.Errorf("the link's target was made (%v)", err)
			}
		})
	}
}

// What it costs when this fails: an image's diskimages-helper, which hdiutil starts and which
// outlives it, holds the turn after the test that attached the image died, and every image test waits
// for it.
func TestTheTurnsFileIsClosedInAProgramATestStarts(t *testing.T) {
	t.Parallel()
	f, err := openTurn(filepath.Join(t.TempDir(), "turn"))
	if err != nil {
		t.Fatal(err)
	}
	flags, err := unix.FcntlInt(f.Fd(), unix.F_GETFD, 0)
	if err != nil || flags&unix.FD_CLOEXEC == 0 {
		t.Errorf("the turn's file has the descriptor flags %#x (%v), and want close-on-exec", flags, err)
	}
	if err := f.Close(); err != nil {
		t.Error(err)
	}
}
