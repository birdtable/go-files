package filestest

import (
	"io"
	"io/fs"
	"testing"
	"time"
)

// ownWait is how long a read of PipeReader's waits in a test that has no deadline.
const ownWait = time.Minute

// PipeReader makes a named pipe at path as Pipe does, and answers its read end, already open, so a
// writer that opens the pipe never waits for a reader and is never refused for the lack of one. It is
// for a test that reads what a program writes to a pipe.
//
// A Read waits for the first writer, and then for its bytes, and answers io.EOF once every writer has
// closed the pipe and its bytes are read; from then on it answers io.EOF alone, whoever opens the
// pipe later. A writer that wrote and closed before the first Read is not missed.
//
// No Read waits for good. One with no byte and no end fails the test once nine tenths of the time
// left to the test's deadline, when that Read began, have gone, or after a minute in a test with no
// deadline, as a benchmark is. It says that no writer came, or that one still holds the pipe, and
// answers an error matching os.ErrDeadlineExceeded, as every Read after it does. It may be called
// from any goroutine, since it ends none; the pipe is closed at the test's end, and a Read then
// answers os.ErrClosed.
//
// It fails the test, saying path, where Pipe does, and where this account may not read a pipe of
// perm. On Windows it skips the test, as Pipe does.
func PipeReader(t testing.TB, path string, perm fs.FileMode) io.Reader {
	t.Helper()
	Pipe(t, path, perm)
	return pipeReader(t, path, ownWait)
}

// waitsUntil is when a read that begins now gives up: a tenth of the time left before t's deadline,
// so the failure is said before the test binary is ended, or own from now where t has none.
func waitsUntil(t testing.TB, own time.Duration) time.Time {
	t.Helper()
	if d, ok := t.(interface{ Deadline() (time.Time, bool) }); ok {
		if at, has := d.Deadline(); has {
			return at.Add(-time.Until(at) / 10)
		}
	}
	return time.Now().Add(own)
}
