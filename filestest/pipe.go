package filestest

import (
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

// Pipe makes a named pipe, a FIFO, at path, with the permission bits of perm less the umask, as
// mkfifo makes one, so a test of a read that must never wait has a pipe to read, with no build tag
// and no syscall of its own. It makes no missing folder, and fails the test, saying path, on any
// error, a name already at path among them. Where the system keeps no named pipe in a folder, on
// Windows, it skips the test, naming the system.
func Pipe(t testing.TB, path string, perm fs.FileMode) {
	t.Helper()
	if noPipes != "" {
		t.Skipf("filestest.Pipe %s: %s", path, noPipes)
	}
	if err := mkfifo(path, uint32(perm.Perm())); err != nil {
		t.Fatalf("filestest.Pipe %s: %v", path, err)
	}
}

// PipeIn makes a named pipe at name beneath root, as Pipe does: in the folder of name opened through
// root, by os.Root's rule for links, so a link on the way that stays inside the root is followed and
// one that leads outside it is refused, and the pipe is made at that folder's handle (mkfifoat), not
// by a path. On macOS, FreeBSD and the others whose mkfifoat golang.org/x/sys does not hold, it is
// made by the path of that folder and then looked at from the folder's handle, and a pipe that is
// not there, made elsewhere as a folder on the way changed, fails the test; a root opened by a path
// that is not absolute fails it there before anything is made. It fails the test,
// saying name and root, for a name that is not local (an absolute name, or one that climbs out by
// ..), for a folder of name that leads outside the root or is missing, and for a name already
// there, a link among them, before it makes anything. The name is checked first, on every system,
// and only then is the test skipped where the system keeps no named pipe in a folder, as by Pipe.
func PipeIn(t testing.TB, root *os.Root, name string, perm fs.FileMode) {
	t.Helper()
	if !filepath.IsLocal(name) {
		t.Fatalf("filestest.PipeIn %s in %s: it is not a local name, and leaves the root", name, root.Name())
	}
	dir, err := root.Open(filepath.Dir(name))
	if err != nil {
		t.Fatalf("filestest.PipeIn %s in %s: %v", name, root.Name(), err)
	}
	defer func() {
		if err := dir.Close(); err != nil {
			t.Errorf("filestest.PipeIn %s in %s: %v", name, root.Name(), err)
		}
	}()
	if noPipes != "" {
		t.Skipf("filestest.PipeIn %s in %s: %s", name, root.Name(), noPipes)
	}
	if err := mkfifoIn(dir, filepath.Base(name), uint32(perm.Perm())); err != nil {
		t.Fatalf("filestest.PipeIn %s in %s: %v", name, root.Name(), err)
	}
}
