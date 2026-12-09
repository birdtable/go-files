package filestest_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/birdtable/go-files/filestest"
)

// PipeIn of a name that leaves the root, by .., by an absolute path or through a link that leads
// outside it, fails the test saying the name, and makes nothing outside, on every system: the name
// is checked before the skip of a system with no named pipe in a folder.
//
// What it costs when this fails: a test that hands PipeIn a name from its fixture makes a pipe
// outside its own folder, or a test on Windows passes a name a Unix run would refuse.
func TestPipeInFailsTheTestForANameThatLeavesTheRoot(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	dir := filepath.Join(base, "root")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("..", filepath.Join(dir, "out")); err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = root.Close() })

	for _, name := range []string{filepath.Join("..", "pipe"), filepath.Join(base, "pipe"), filepath.Join("out", "pipe")} {
		r := (&recorder{TB: t}).run(func(r *recorder) { filestest.PipeIn(r, root, name, 0o600) })
		r.end()
		if !r.failed || r.skipped || !r.says(name) {
			t.Errorf("PipeIn(%q): failed %v, skipped %v, said %q, and want the test failed saying the name", name, r.failed, r.skipped, r.said)
		}
	}
	if _, err := os.Lstat(filepath.Join(base, "pipe")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("a name outside the root after the refusals: %v, and want nothing there", err)
	}
}
