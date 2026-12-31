package filestest_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/birdtable/go-files/filestest"
)

// Pipe, PipeIn and PipeReader on Windows, which keeps no named pipe in a folder, skip the test with a
// reason that names Windows, and make nothing; PipeIn's name is checked first, so a name in the root
// reaches the skip.
//
// What it costs when this fails: a caller's test of a pipe fails on Windows, or passes there
// having tested nothing, with no word of why.
func TestPipeAndPipeInSkipOnWindowsNamingTheSystem(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = root.Close() })
	path := filepath.Join(dir, "pipe")

	for what, call := range map[string]func(*recorder){
		"Pipe":       func(r *recorder) { filestest.Pipe(r, path, 0o600) },
		"PipeIn":     func(r *recorder) { filestest.PipeIn(r, root, "pipe", 0o600) },
		"PipeReader": func(r *recorder) { filestest.PipeReader(r, path, 0o600) },
	} {
		r := (&recorder{TB: t}).run(call)
		r.end()
		if !r.skipped || r.failed || !r.says("Windows") {
			t.Errorf("%s: skipped %v, failed %v, said %q, and want the test skipped naming Windows", what, r.skipped, r.failed, r.said)
		}
		if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("%s: %s after the skip: %v, and want nothing there", what, path, err)
		}
	}
}
