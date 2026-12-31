//go:build unix

package filestest_test

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"golang.org/x/sys/unix" //nolint:depguard // arch.ports.24: the test opens the pipe with O_NONBLOCK, which fails where no reader holds it; go-files is the platform library that holds the system calls

	"github.com/birdtable/go-files/filestest"
)

// writer opens the pipe at path to write, which the system refuses at once where no reader holds it.
func writer(t *testing.T, path string) *os.File {
	t.Helper()
	f, err := os.OpenFile(path, os.O_WRONLY|unix.O_NONBLOCK, 0)
	if err != nil {
		t.Fatalf("open %s to write: %v, and want PipeReader's read end there", path, err)
	}
	return f
}

// writes writes s to f, and closes it where last.
func writes(t *testing.T, f *os.File, s string, last bool) {
	t.Helper()
	_, err := f.WriteString(s)
	if last {
		err = errors.Join(err, f.Close())
	}
	if err != nil {
		t.Fatalf("write %q to %s: %v", s, f.Name(), err)
	}
}

// PipeReader's end is open before any writer, misses no writer that wrote and closed before the
// first read, holds the pipe open from one writer to the next while one is there, and answers its
// end once the last has closed, one that wrote nothing among them, and on every read after.
//
// What it costs when this fails: a test of what a program writes to a pipe reads an end that is not
// one, and passes or fails by which of the two ran first.
func TestPipeReaderReadsEachWriterToTheEndOfTheLast(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()

	early := filepath.Join(dir, "early")
	r := filestest.PipeReader(t, early, 0o600)
	writes(t, writer(t, early), "all of it", true)
	for _, want := range []string{"all of it", ""} {
		if b, err := io.ReadAll(r); err != nil || string(b) != want {
			t.Errorf("the pipe of a writer that closed before the first read holds %q (%v), and want %q", b, err, want)
		}
	}

	two := filepath.Join(dir, "two")
	r = filestest.PipeReader(t, two, 0o600)
	first, second := writer(t, two), writer(t, two)
	writes(t, first, "a", true)
	b := make([]byte, 8)
	if n, err := r.Read(b); err != nil || string(b[:n]) != "a" {
		t.Errorf("the first writer's bytes are %q (%v), and want a", b[:n], err)
	}
	writes(t, second, "b", true)
	if b, err := io.ReadAll(r); err != nil || string(b) != "b" {
		t.Errorf("after the first writer closed, the pipe holds %q (%v), and want b, the second's", b, err)
	}

	silent := filepath.Join(dir, "silent")
	r = filestest.PipeReader(t, silent, 0o600)
	writes(t, writer(t, silent), "", true)
	if b, err := io.ReadAll(r); err != nil || len(b) != 0 {
		t.Errorf("the pipe of a writer that wrote nothing holds %q (%v), and want its end", b, err)
	}
}

// A read begun before the first writer waits for it, and does not answer the pipe's end.
//
// What it costs when this fails: a test that reads before the program has opened its pipe sees an
// empty answer, and says that the program wrote nothing.
func TestPipeReaderWaitsForTheFirstWriter(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "pipe")
	r := &recorder{TB: t}
	defer r.end()
	// The first read is seen to wait: it ends at its bound, and never with io.EOF.
	if n, err := filestest.PipeReaderWaiting(r, path+".none", 0o600, 200*time.Millisecond).Read(make([]byte, 1)); n != 0 || !errors.Is(err, os.ErrDeadlineExceeded) {
		t.Errorf("a read with no writer answers %d bytes and %v, and want it to wait to its bound", n, err)
	}

	pipe := filestest.PipeReader(t, path, 0o600)
	type answer struct {
		b   []byte
		err error
	}
	got := make(chan answer, 1)
	go func() {
		b, err := io.ReadAll(pipe)
		got <- answer{b, err}
	}()
	writes(t, writer(t, path), "late", true)
	if a := <-got; a.err != nil || string(a.b) != "late" {
		t.Errorf("a read begun before the writer holds %q (%v), and want late", a.b, a.err)
	}
}

// A read past its bound fails the test and answers os.ErrDeadlineExceeded, saying that no writer came
// or that one still holds the pipe, one that wrote and one that did not, by the test's deadline and
// by its own bound; every read after it answers the same at once.
//
// What it costs when this fails: a program that never opens its pipe, or never closes it, holds the
// whole test run until it is ended, and the failure does not say which of the two it was.
func TestPipeReaderPastItsBoundSaysWhetherAWriterHoldsThePipe(t *testing.T) {
	t.Parallel()
	const none, holds = "no writer came", "a writer still holds the pipe"
	for name, c := range map[string]struct {
		open  bool
		wrote string
		says  string
	}{"none": {false, "", none}, "silent": {true, "", holds}, "wrote": {true, "x", holds}} {
		for bound, own := range map[string]time.Duration{"deadline": time.Hour, "own": 200 * time.Millisecond} {
			t.Run(name+" "+bound, func(t *testing.T) {
				t.Parallel()
				path := filepath.Join(t.TempDir(), "pipe")
				r := &recorder{TB: t}
				defer r.end()
				var tb testing.TB = r
				if bound == "deadline" {
					tb = timed{r, time.Now().Add(2 * time.Second)}
				}
				pipe := filestest.PipeReaderWaiting(tb, path, 0o600, own)
				if c.open {
					f := writer(t, path)
					defer func() { _ = f.Close() }()
					writes(t, f, c.wrote, false)
				}
				b, err := io.ReadAll(pipe)
				if string(b) != c.wrote || !errors.Is(err, os.ErrDeadlineExceeded) {
					t.Errorf("the pipe holds %q (%v), and want %q and the bound's error", b, err, c.wrote)
				}
				if !r.failed || !r.says(c.says) || !r.says(path) {
					t.Errorf("failed %v, said %q, and want the test failed saying %q and the path", r.failed, r.said, c.says)
				}
				if _, again := pipe.Read(make([]byte, 1)); !errors.Is(again, os.ErrDeadlineExceeded) || len(r.said) != 1 {
					t.Errorf("the next read answers %v, and the test failed %d times, and want the same error and one failure", again, len(r.said))
				}
			})
		}
	}
}

// The pipe is closed at the test's end: a read that waits then ends with os.ErrClosed and fails no
// test, as does one that begins after it.
//
// What it costs when this fails: a goroutine left reading fails a test that is over, which ends the
// test binary, or reads a file another test has opened since under the same descriptor.
func TestPipeReaderIsClosedAtTheTestsEnd(t *testing.T) {
	t.Parallel()
	r := &recorder{TB: t}
	pipe := filestest.PipeReader(r, filepath.Join(t.TempDir(), "pipe"), 0o600)
	got := make(chan error, 1)
	go func() {
		_, err := pipe.Read(make([]byte, 1))
		got <- err
	}()
	r.end()
	if err := <-got; !errors.Is(err, os.ErrClosed) {
		t.Errorf("a read at the test's end answers %v, and want os.ErrClosed", err)
	}
	if _, err := pipe.Read(make([]byte, 1)); !errors.Is(err, os.ErrClosed) || r.failed {
		t.Errorf("a read after the test's end answers %v, the test failed %v, said %q, and want os.ErrClosed alone", err, r.failed, r.said)
	}
}

// PipeReader fails the test, saying the path, where a name is already there, which it neither opens
// nor reads, and where perm lets this account read nothing.
//
// What it costs when this fails: a test reads a pipe or a file that is not the one it made.
func TestPipeReaderFailsTheTestForANameThatIsThereAndAPipeItMayNotRead(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	taken := filepath.Join(dir, "taken")
	filestest.WriteFile(t, taken, []byte("x"))
	perms := map[string]os.FileMode{taken: 0o600}
	if os.Geteuid() != 0 { //nolint:forbidigo // arch.ports.24: go-files is the platform library; root reads a pipe whatever its mode, so the unreadable case has nothing to show
		perms[filepath.Join(dir, "shut")] = 0o200
	}
	for path, perm := range perms {
		r := (&recorder{TB: t}).run(func(r *recorder) { filestest.PipeReader(r, path, perm) })
		r.end()
		if !r.failed || r.skipped || !r.says(path) {
			t.Errorf("PipeReader(%s, %v): failed %v, skipped %v, said %q, and want the test failed saying the path", path, perm, r.failed, r.skipped, r.said)
		}
	}
}
