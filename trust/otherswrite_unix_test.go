//go:build darwin || linux

package trust

import (
	"os"
	"testing"
)

// What it costs when this fails: on a real disk a folder of this account's alone is told as one
// another can write, or one its group can write as none, as Debian's umask 0002 makes each folder:
// the group is this account's alone there, which OthersWrite does not say, and OwnGroup does.
func TestOthersWriteOnThisDiskReadsTheModeOfTheFolderItHolds(t *testing.T) {
	t.Parallel()
	d := realDir(t)
	f := hold(t, d, ".")
	for _, c := range []struct {
		perm os.FileMode
		want []letIn
	}{
		{0o700, nil},
		{0o755, nil},
		{0o775, []letIn{{Fix{Clear: 0o022}, "can be written by its group"}}},
		{0o777, []letIn{{Fix{Clear: 0o022}, "can be written by its group and others"}}},
	} {
		if err := os.Chmod(d, c.perm); err != nil {
			t.Fatal(err)
		}
		got, err := OthersWrite(f)
		wantOthers(t, "a folder of mode "+c.perm.String(), f.Name(), got, err, c.want...)
	}
}
