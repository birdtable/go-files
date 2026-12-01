package lock

import (
	"errors"
	"testing"
)

// umaskTake is refused: Windows has no umask.
func umaskTake(string, string) error { return errors.New("Windows has no umask") }

// dropped returns once the system has dropped a killed holder's lock at path, which Windows does a
// moment after the process ends: a Wait with no note to remove takes it and lets go.
func dropped(t *testing.T, path string) {
	t.Helper()
	l, err := Wait(t.Context(), path, "")
	if err != nil {
		t.Fatal(err)
	}
	if err := l.Release(); err != nil {
		t.Fatal(err)
	}
}
