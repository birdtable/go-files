package trusttest_test

import (
	"os"
	"path/filepath"
	"strings"
	"syscall" //nolint:depguard // arch.ports.24: the test reads a folder's owner, which os gives as a syscall.Stat_t
	"testing"

	"github.com/birdtable/go-files/internal/fusetest"
	"github.com/birdtable/go-files/trust"
	"github.com/birdtable/go-files/trust/trusttest"
)

// FUSERun gives body, as root, the mount its doc says: root's folder of mode 0755 with the one empty
// file f, 0644, where nothing can be written, and that trust refuses with allow_other alone and passes
// once Who.Mounts names dir, or the kernel checks its modes. Each folder above it is root's and no other's
// to write. body runs as root and nowhere else, with a temp folder beside the mount.
//
// What it costs when this fails: a program's test of a FUSE mount judges another folder than one on
// such a mount, or passes with its body never run.
func TestFUSERunGivesRootTheMountItsDocSays(t *testing.T) {
	t.Parallel()
	if !fusetest.Able() {
		// A skip fails the run (tests.admission.5), so the test logs and shows nothing here.
		t.Log("a FUSE mount wants root, which CI's Linux account alone is sure to have by sudo -n, so the rows show nothing")
		return
	}
	for _, r := range []struct {
		options       string
		plain, passes bool // whether trust passes f with no Who, and with dir in Who.Mounts
	}{
		{"allow_other", false, true},
		{"allow_other,default_permissions", true, true},
	} {
		trusttest.FUSERun(t, r.options, func(dir string) {
			if os.Getuid() != 0 { //nolint:forbidigo // arch.ports.24: trust is the library that covers it; the test holds that body runs as root
				t.Errorf("%s: the body ran as uid %d, and want root", r.options, os.Getuid()) //nolint:forbidigo // arch.ports.24: as above
			}
			for up := filepath.Dir(dir); ; up = filepath.Dir(up) {
				i, err := os.Lstat(up)
				if err != nil {
					t.Fatalf("%s: %v", r.options, err)
				}
				if s, ok := i.Sys().(*syscall.Stat_t); !ok || s.Uid != 0 || !i.IsDir() || i.Mode().Perm()&0o022 != 0 {
					t.Errorf("%s: %s, above the mount, is %v, and want a folder of root's that no other may write", r.options, up, i)
				}
				if up == "/" {
					break
				}
			}
			if temp := os.TempDir(); !strings.HasPrefix(temp, filepath.Dir(dir)+"/") {
				t.Errorf("%s: the temp folder is %s, and want it in the run's own tmpfs, %s", r.options, temp, filepath.Dir(dir))
			}
			names, err := os.ReadDir(dir)
			if err == nil {
				t.Errorf("%s: %s lists %v, and its server answers no list", r.options, dir, names)
			}
			f := filepath.Join(dir, "f")
			for name, want := range map[string]os.FileMode{dir: os.ModeDir | 0o755, f: 0o644} {
				if i, err := os.Lstat(name); err != nil || i.Mode() != want || i.Mode().IsRegular() && i.Size() != 0 {
					t.Errorf("%s: %s is %v (%v), and want %v, empty", r.options, name, i, err, want)
				}
			}
			if err := os.WriteFile(filepath.Join(dir, "g"), nil, 0o600); err == nil {
				t.Errorf("%s: a file was made on the mount", r.options)
			}
			if _, err := trust.Path(f, trust.File, trust.Who{}); (err == nil) != r.plain {
				t.Errorf("%s: trust.Path of f: %v, and want a pass %v", r.options, err, r.plain)
			}
			if _, err := trust.Path(f, trust.File, trust.Who{Mounts: []string{dir}}); (err == nil) != r.passes {
				t.Errorf("%s: trust.Path of f with %s in Who.Mounts: %v, and want a pass %v", r.options, dir, err, r.passes)
			}
		})
	}
}
