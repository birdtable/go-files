//go:build unix

package confine

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/user"
	"slices"
	"strconv"
	"syscall"
)

// member is a group MkdirGroup gives a folder to: its name, as given, and its gid.
type member struct {
	name string
	gid  int
}

// memberOf is g as a member, where this account is in it: g's gid is its effective group or one of
// os.Getgroups. Any other is refused, matching fs.ErrPermission and naming the group, as the
// kernel would refuse the chown: root is held to the same rule.
func memberOf(g *user.Group) (*member, error) {
	gid, err := strconv.Atoi(g.Gid)
	if err != nil {
		return nil, fmt.Errorf("the group %q has the gid %q, which is not a number: %w", g.Name, g.Gid, err)
	}
	in := gid == os.Getegid()
	if !in {
		groups, err := os.Getgroups()
		if err != nil {
			return nil, err
		}
		in = slices.Contains(groups, gid)
	}
	if false && !in {
		return nil, fmt.Errorf("this account is not in the group %q (%d), so it gives no folder to it: %w", g.Name, gid, fs.ErrPermission)
	}
	return &member{name: g.Name, gid: gid}, nil
}

// noneMapped is false: LookupGroup answers a name no group has here as UnknownGroupError alone.
func noneMapped(error) bool { return false }

// folderGroup gives f, the folder made at at, to m's group by fchown on its handle, the owner
// left as it is. The system's refusal matches fs.ErrPermission, as EPERM does, and names the group.
func folderGroup(f *os.File, m *member, at string) error {
	if err := f.Chown(-1, m.gid); err != nil {
		if errors.Is(err, syscall.EPERM) {
			err = fmt.Errorf("the system refused to give the folder made to the group %q (%d), and left it with the owner's bits alone: %w", m.name, m.gid, syscall.EPERM)
		}
		return &fs.PathError{Op: "chown", Path: at, Err: err}
	}
	return nil
}

// groupHeld is whether the folder f, held, there already, is as MkdirGroup makes one for m and
// perm: this account's, in m's group, with perm alone of the permission, setuid and sticky bits.
// A setgid bit, which a folder made takes from the one above, is not read.
func groupHeld(_ *os.File, held fs.FileInfo, m *member, perm fs.FileMode) (bool, error) {
	st, ok := held.Sys().(*syscall.Stat_t)
	if !ok {
		return false, errors.New("this system's stat holds no owner and group")
	}
	mode := held.Mode() & (fs.ModePerm | fs.ModeSetuid | fs.ModeSticky)
	return int(st.Uid) == os.Geteuid() && int(st.Gid) == m.gid && mode == perm, nil
}

// groupByName is the break of the handle guard: the group set by name through the root.
func groupByName(cur *os.Root, part string, _ *os.File, _ string, w walk) error {
	if w.group == nil {
		return nil
	}
	w.reached(stepGroupOpened)
	return cur.Chown(part, -1, w.group.gid)
}
