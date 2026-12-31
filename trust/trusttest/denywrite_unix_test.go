//go:build unix

package trusttest_test

import (
	"io/fs"
	"os"
	"testing"
)

// state is p's mode, a link's own for a link.
func state(t *testing.T, p string) string {
	t.Helper()
	info, err := os.Lstat(p)
	if err != nil {
		t.Fatal(err)
	}
	return info.Mode().String()
}

// isRoot is whether this account is root, which no mode keeps from writing.
func isRoot() bool { return os.Geteuid() == 0 } //nolint:forbidigo // arch.ports.24: go-files is the platform library; its tests ask whether a mode keeps this account out

// What it costs when this fails: a test that shuts a sticky or shared folder tests one of another
// mode, or finds it without those bits after.
func TestDenyWriteOnUnixClearsTheThreeWriteBitsAndNoOther(t *testing.T) {
	t.Parallel()
	for _, folder := range []bool{false, true} {
		p, _ := private(t, folder)
		beside := 0o755 | fs.ModeSetuid // a bit the owner may give a file on every Unix, and below a folder
		if folder {
			beside = 0o777 | fs.ModeSticky
		}
		for _, mode := range []fs.FileMode{0o777, 0o620, beside} {
			if err := os.Chmod(p, mode); err != nil {
				t.Fatal(err)
			}
			before := states(t, p)
			info, err := os.Stat(p)
			if err != nil {
				t.Fatal(err)
			}
			r, restore, ok := denyWrite(t, p)
			if !ok {
				continue
			}
			if got, want := state(t, p), (info.Mode() &^ 0o222).String(); got != want {
				t.Errorf("mode %v, shut: %s, and want %s", mode, got, want)
			}
			restore()
			wantStates(t, "after restore", before)
			r.end()
			if r.failed {
				t.Errorf("mode %v: %q", mode, r.said)
			}
		}
	}
}
