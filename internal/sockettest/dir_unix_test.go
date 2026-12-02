//go:build unix

package sockettest

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The folder is below the temp folder where a socket's name fits there, and the system's /tmp is
// not even resolved; it is below /tmp only where a folder below the temp folder is too long.
//
// What it costs when this fails: every socket test binds below /tmp, outside the temp folder
// a run asked for, on every system and under every TMPDIR, or one whose TMPDIR is long fails
// for a name past sun_path.
func TestTheFolderIsBelowTheTempFolderAndBelowTmpOnlyWhereThatIsTooLong(t *testing.T) {
	t.Parallel()
	short := func() string {
		t.Helper()
		tmp, err := filepath.EvalSymlinks("/tmp")
		if err != nil {
			t.Fatal(err)
		}
		d, err := os.MkdirTemp(tmp, "st")
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.RemoveAll(d) })
		return d
	}
	long := filepath.Join(short(), strings.Repeat("l", 120))
	if err := os.Mkdir(long, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name, temp, want string
		calls            int
	}{
		{"a temp folder that fits", short(), "", 0},
		{"a temp folder too long", long, short(), 1},
	} {
		calls := 0
		tmp := func() (string, error) {
			calls++
			if c.want == "" {
				return "", errors.New("the system's /tmp was resolved")
			}
			return c.want, nil
		}
		want := c.want
		if want == "" {
			want = c.temp
		}
		if d := dir(t, "s", "/sock", c.temp, tmp); filepath.Dir(d) != want || calls != c.calls {
			t.Errorf("%s: the folder is %s, with /tmp resolved %d times, and want it below %s, with /tmp resolved %d times", c.name, d, calls, want, c.calls)
		}
	}
}
