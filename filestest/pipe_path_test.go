//go:build unix && !(linux || netbsd || openbsd || solaris)

package filestest_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/birdtable/go-files/filestest"
)

// On macOS and FreeBSD, where PipeIn makes the pipe by the folder's path, PipeIn in a root opened
// by a name that is not absolute fails the test before anything is made, saying the path is not
// absolute: a change of the working folder after the open would send that path to another place.
//
// What it costs when this fails: a test that opens its root by a relative name and then changes
// folder has its pipe made, and left, in another folder than its root, or fails for a missing one.
func TestPipeInFailsTheTestInARootOpenedByANameThatIsNotAbsolute(t *testing.T) {
	base := t.TempDir()
	t.Chdir(base)
	if err := os.Mkdir("root", 0o700); err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot("root")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = root.Close() })
	r := (&recorder{}).run(func(r *recorder) { filestest.PipeIn(r, root, "pipe", 0o600) })
	r.end()
	if !r.failed || !r.says("not absolute") {
		t.Errorf("PipeIn in a root opened as root: failed %t, said %q, and want a failure saying the path is not absolute", r.failed, r.said)
	}
	if _, err := os.Lstat(filepath.Join(base, "root", "pipe")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("PipeIn made root/pipe, or it cannot be looked at: %v", err)
	}
}
