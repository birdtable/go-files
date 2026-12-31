package filestest

import (
	"io"
	"io/fs"
	"testing"
	"time"
)

// WaitsUntil is waitsUntil, for its test.
func WaitsUntil(t testing.TB, own time.Duration) time.Time {
	t.Helper()
	return waitsUntil(t, own)
}

// PipeReaderWaiting is PipeReader with own in ownWait's place.
func PipeReaderWaiting(t testing.TB, path string, perm fs.FileMode, own time.Duration) io.Reader {
	t.Helper()
	Pipe(t, path, perm)
	return pipeReader(t, path, own)
}
