//go:build darwin && !osusergo

package confine

import (
	"os/user"
	"path/filepath"
	"slices"
	"strconv"
	"testing"
)

// On macOS MkdirGroup takes a group this account is in that getgroups does not answer, which
// getgroups' 16 leave out for an account in 17 or more: its membership is read from the directory
// service, as the kernel reads it, and the folder made is in that group with the mode asked,
// which only the kernel's own chown can give it. CI's macOS jobs put the runner's account in new
// groups until the directory service has it in 17 or more, and a group made after the job's
// processes started is in no credential of theirs.
//
// What it costs when this fails: an account in more than 16 groups, as an admin on a Mac often is,
// is refused, matching fs.ErrPermission, a group it is in, and no folder for that group is made.
func TestMkdirGroupTakesAGroupPastGetgroupsOnMacOS(t *testing.T) {
	t.Parallel()
	held := heldGids(t)
	more, err := beyondCred()
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("getgroups and the effective group answer %d gids, the directory service %d", len(held), len(more))
	name := ""
	for _, gid := range more {
		if slices.Contains(held, gid) {
			continue
		}
		g, err := user.LookupGroupId(strconv.Itoa(gid))
		if err != nil {
			continue
		}
		if back, err := user.LookupGroup(g.Name); err == nil && back.Gid == g.Gid {
			name = g.Name
			break
		}
	}
	if name == "" {
		noneFound(t, "group the directory service has this account in past the groups getgroups answers")
		return
	}
	dir := t.TempDir()
	r, err := MkdirGroup(rootAt(t, dir), "new", name, 0o750)
	if err != nil {
		t.Fatalf("MkdirGroup for %q, a group past those getgroups answers: %v, and want it made", name, err)
	}
	r.Close()
	wantGrouped(t, filepath.Join(dir, "new"), name, 0o750)
}
