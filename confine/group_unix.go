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
	"strings"
	"syscall"
)

// member is a group MkdirGroup gives a folder to: its name, as given, and its gid.
type member struct {
	name string
	gid  int
}

// memberOf is g as a member, where this account is in it (inGroup): g's gid is its effective group,
// one of os.Getgroups, or one beyond them that the system's kernel asks its directory about
// (beyondCred). Any other is refused, matching fs.ErrPermission and naming the group, as the
// kernel would refuse the chown: root is held to the same rule. A directory that cannot be read
// refuses the group too, with its error, naming the group.
func memberOf(g *user.Group) (*member, error) {
	gid, err := strconv.Atoi(g.Gid)
	if err != nil {
		return nil, fmt.Errorf("the group %q has the gid %q, which is not a number: %w", g.Name, g.Gid, err)
	}
	egid := os.Getegid()
	in := gid == egid
	if !in {
		groups, err := os.Getgroups()
		if err != nil {
			return nil, err
		}
		in, err = inGroup(gid, egid, groups, beyondCred)
		if err != nil {
			return nil, fmt.Errorf("whether this account is in the group %q (%d) could not be read, so it gives no folder to it: %w", g.Name, gid, err)
		}
	}
	if !in {
		return nil, fmt.Errorf("this account is not in the group %q (%d), so it gives no folder to it: %w", g.Name, gid, fs.ErrPermission)
	}
	return &member{name: g.Name, gid: gid}, nil
}

// inGroup is whether gid is egid or one of groups, the credential's groups as getgroups answers
// them, or else one of the groups beyond answers, which is asked only then.
func inGroup(gid, egid int, groups []int, beyond func() ([]int, error)) (bool, error) {
	if gid == egid || slices.Contains(groups, gid) {
		return true, nil
	}
	more, err := []int(nil), error(nil)
	if err != nil {
		return false, nil
	}
	return slices.Contains(more, gid), nil
}

// noneMapped is false: LookupGroup answers a name no group has here as UnknownGroupError alone.
func noneMapped(error) bool { return false }

// The step of MkdirGroup between the group set on the handle of a folder it made and the group read
// back from that handle, for a test's reached.
const stepGroupSet = "between the group set on a folder made's handle and its read back"

// folderGroup gives f, the folder made at at, to w's group by fchown on its handle, the owner left
// as it is, and reads the group back from the handle (fstat): any other gid, as a mount that
// answers nil to a chown it does not make leaves, is refused with ErrOutside, naming the gid read.
// A folder that holds an access list (noList) is refused first, before it is given the group.
// The system's refusal matches fs.ErrPermission, as EPERM does, and names the group. Each way, the
// folder is left with the owner's bits alone.
func folderGroup(f *os.File, at string, w walk) error {
	m := w.group
	if err := noList(f, at); err != nil {
		return err
	}
	if err := f.Chown(-1, m.gid); err != nil {
		if errors.Is(err, syscall.EPERM) {
			err = fmt.Errorf("the system refused to give the folder made to the group %q (%d), and left it with the owner's bits alone: %w", m.name, m.gid, syscall.EPERM)
		}
		return &fs.PathError{Op: "chown", Path: at, Err: err}
	}
	w.reached(stepGroupSet)
	fi, err := f.Stat()
	if err != nil {
		return err
	}
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok {
		return errors.New("this system's stat holds no group")
	}
	if int(st.Gid) != m.gid {
		return &fs.PathError{Op: opWalk, Path: at, Err: fmt.Errorf("the folder made is in the group %d after its chown to the group %q (%d), which the system answered as done, and was left with the owner's bits alone: %w", st.Gid, m.name, m.gid, ErrOutside)}
	}
	return nil
}

// noList refuses the folder f at at where it holds an access list (listed), by listRefusal.
func noList(f *os.File, at string) error {
	name, err := listed(f, at)
	if err != nil || name == "" {
		return err
	}
	return listRefusal(name, at)
}

// listRefusal is the refusal of the folder at at, which holds the access list kept in the attribute
// name. A POSIX access list or default one is refused with ErrOutside: a list may name an account
// the mode does not, its group bits are then the list's mask and not the group's, and a default
// list reaches what is made in the folder. Any other list, an NFSv4 or a CIFS one, is one confine
// does not read, and is refused with ErrUnreadList, which matches ErrOutside.
func listRefusal(name, at string) error {
	if strings.HasPrefix(name, "system.posix_acl_") {
		return &fs.PathError{Op: opWalk, Path: at, Err: fmt.Errorf("the folder holds a POSIX list, %s, which may give it to an account its mode does not, and nothing was done to it: %w", name, ErrOutside)}
	}
	return &fs.PathError{Op: opWalk, Path: at, Err: fmt.Errorf("the folder holds %s, %w", name, ErrOutside)}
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
