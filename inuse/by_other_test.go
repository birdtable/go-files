//go:build !windows

package inuse_test

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/birdtable/go-files/inuse"
)

// No system but Windows can be asked, and says so for every path, one with no file among them,
// rather than answer that nobody uses it.
//
// What it costs when this fails: a program on Linux or macOS tells a person that nobody uses a file
// it never asked about.
func TestOffWindowsTheSystemCannotBeAsked(t *testing.T) {
	t.Parallel()
	for _, path := range []string{filepath.Join(t.TempDir(), "gone"), t.TempDir(), "kiln.txt", ""} {
		programs, err := inuse.By(path)
		if programs != nil || !errors.Is(err, inuse.ErrCannotAsk) || !errors.Is(err, errors.ErrUnsupported) {
			t.Errorf("By(%q) = %v, %v, want none, ErrCannotAsk and errors.ErrUnsupported", path, programs, err)
		}
	}
}
