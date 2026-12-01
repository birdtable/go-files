package secondconsumer_test

import (
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/birdtable/go-files/lock"
	"github.com/birdtable/go-files/write"
)

// lockViolation is ERROR_LOCK_VIOLATION: a read or write of a range another handle holds locked.
const lockViolation = syscall.Errno(33)

// On Windows the watcher holds its own log with lock.Take, which locks the log's first byte, and
// then logs a firing with write.Append, whose own hold is a byte past any log's end. A log of a
// whole line is written past the locked byte, so the line goes in. An empty log, here one lock.Take
// made, takes Append's write at byte 0, and a one-byte log takes Append's read of its last byte, at
// byte 0: each is the locked range, so Append is neither let in nor kept waiting, and fails at once
// with ERROR_LOCK_VIOLATION, and the line goes nowhere. This is the case write.Append's doc names.
//
// What it costs when this fails: write.Append's doc says of an empty or one-byte log under
// lock.Take something Windows does not do, and a program that reads it either holds its log with
// lock.Take expecting its lines to go in, and loses them, or retries a failure that never comes.
func TestTheWatchersLogUnderItsOwnLockTakeOnWindows(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name   string
		before []string // the lines Append logs before the hold; nil makes no log, and lock.Take makes it empty
		want   error    // what Append answers under the hold
		holds  string   // the log once the hold is let go
	}{
		{"an empty log lock.Take made", nil, lockViolation, ""},
		{"a one-byte log", []string{""}, lockViolation, "\n"},
		{"a log of a whole line", []string{"cone 6 reached"}, nil, "cone 6 reached\nheld\n"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			root, err := os.OpenRoot(dir)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = root.Close() }()
			for _, line := range c.before {
				if err := write.Append(t.Context(), root, logName, []byte(line), logCap, logOptions()...); err != nil {
					t.Fatal(err)
				}
			}
			l, err := lock.Take(filepath.Join(dir, logName), "")
			if err != nil {
				t.Fatal(err)
			}
			appended := write.Append(t.Context(), root, logName, []byte("held"), logCap, logOptions()...)
			if err := l.Release(); err != nil { // before the read back, which the locked byte would refuse
				t.Fatal(err)
			}
			if !errors.Is(appended, c.want) { // errors.Is of nil wants nil
				t.Errorf("Append to %s under lock.Take: %v, and want %v", c.name, appended, c.want)
			}
			if b, err := root.ReadFile(logName); err != nil || string(b) != c.holds {
				t.Errorf("%s holds %q (%v) once the hold is let go, and want %q", c.name, b, err, c.holds)
			}
		})
	}
}
