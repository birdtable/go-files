//go:build unix

package trust

import (
	"os"
	"path/filepath"
	"testing"
)

// groupOfNilFails is whether GroupOf of a nil file answers an error: on Unix, where it reads a
// descriptor.
const groupOfNilFails = true

// GroupOf reads the gid of an open folder, a root's included, and of an open file, with ok true:
// each name is given each of this account's groups in turn by os.Chown, and GroupOf of a handle
// opened after it reads that group. A closed file is an error with ok false, never a group.
//
// What it costs when this fails: a program that checks which group may write its folder reads a
// gid that is not the file's, or none, and trusts or refuses the wrong group.
func TestGroupOfReadsTheGidOfAnOpenFolderAndFile(t *testing.T) {
	t.Parallel()
	groups, err := os.Getgroups() //nolint:forbidigo // arch.ports.24: trust is the library that covers it; the test reads this account's groups to give each name one
	if err != nil || len(groups) == 0 {
		t.Fatalf("this account's groups: %v (%v), and the test gives each name one of them", groups, err)
	}
	groups = append([]int{os.Getegid()}, groups[:min(len(groups), 3)]...) //nolint:forbidigo // arch.ports.24: trust is the library that covers it; this account's own group is one a name may be given
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "file"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	for _, name := range []string{".", "file"} {
		for _, want := range groups {
			if err := root.Chown(name, -1, want); err != nil { //nolint:forbidigo // arch.ports.24: trust is the library that covers it; the group set here is the truth GroupOf must read
				t.Fatalf("give %q the group %d, one of this account's: %v", name, want, err)
			}
			f, err := root.Open(name)
			if err != nil {
				t.Fatal(err)
			}
			gid, ok, err := GroupOf(f)
			f.Close()
			if int64(gid) != int64(want) || !ok || err != nil {
				t.Errorf("GroupOf %q, given the group %d: %d, %v (%v), and want %d, true", name, want, gid, ok, err, want)
			}
			if gid, ok, err := GroupOf(f); err == nil || ok || gid != 0 {
				t.Errorf("GroupOf %q once closed: %d, %v (%v), and want an error", name, gid, ok, err)
			}
		}
	}
}
