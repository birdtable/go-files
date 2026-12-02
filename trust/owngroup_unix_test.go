//go:build unix

package trust

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// What it costs when this fails: a checkout made under umask 002, its files 0664 in 0775 folders of
// the account's own group, is refused when the caller lets that group in, or passes after a file is
// given to a group another account may be in, and that account changes what the program runs.
func TestAGroupWritableCheckoutPassesWhereItsGroupIsLetInAndNotOnceAnotherGroupHasAFile(t *testing.T) {
	t.Parallel()
	own := uint32(os.Getegid())
	other := -1
	groups, err := os.Getgroups()
	if err != nil {
		t.Fatal(err)
	}
	for _, g := range groups {
		if uint32(g) != own {
			other = g
			break
		}
	}
	if other < 0 {
		t.Fatalf("this account is in no group but %d, so no file can be given another: run the tier as an account in two groups", own)
	}
	d := realDir(t)
	folder, file := filepath.Join(d, "checkout"), filepath.Join(d, "checkout", "roster.toml")
	mk(t, folder, Folder, 0o775)
	mk(t, file, File, 0o664)
	for _, p := range []string{folder, file} {
		if err := os.Lchown(p, -1, int(own)); err != nil {
			t.Fatal(err)
		}
	}
	who := Who{Group: func(g uint32) bool { return g == own }}
	if _, err := Path(file, File, who); err != nil {
		t.Errorf("the account's own group let in: %v", err)
	}
	if err := os.Lchown(file, -1, other); err != nil {
		t.Fatal(err)
	}
	if _, err := Path(file, File, who); !errors.Is(err, ErrOthersWrite) {
		t.Errorf("the file given the group %d: %v, and want ErrOthersWrite", other, err)
	}
}
