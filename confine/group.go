package confine

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/user"
	"path/filepath"
)

// The step of MkdirGroup between the open of a folder it made and its group set on that handle, for
// a test's reached.
const stepGroupOpened = "between the open of a folder made and its group set on its handle"

// MkdirGroup makes each missing folder of name beneath root as this account and one named group
// reach it, and answers the last as a root of its own: Mkdir in every respect but the group, the
// mode and the last folder's check. group is a group's name, looked up by os/user.LookupGroup on
// every system; a name no group has is refused with an error matching fs.ErrNotExist, and a group
// this account is not in (its effective group and os.Getgroups on Unix, the token's enabled
// groups on Windows) with one matching fs.ErrPermission, both naming the group, before anything
// is made. On macOS, whose getgroups answers at most 16 groups, a group past them is looked up as
// the kernel looks it up: in the groups the directory service has the account of the effective
// uid in (getgrouplist, by os/user without cgo), and a directory that cannot be read refuses the
// group with its error. A program built with osusergo reads /etc/group there, not the directory
// service, so it takes the 16 alone and refuses any group past them with fs.ErrPermission.
//
// perm is 0o750, the group reads and searches, or 0o710, the group searches alone; nothing is
// given to other accounts. Any other perm is refused with fs.ErrInvalid before anything is made,
// on every system. So is name ".", which names no folder to make. "No other account" holds for a
// group that takes in only the folder's peers: a group every account is in, as Users, Authenticated
// Users or Everyone on Windows or users on Unix, gives the folder to every account, and the call
// takes it as it takes any group this account is in.
//
// On Unix each folder is made with the owner's bits alone, then, on the handle of the very folder
// opened and checked as Mkdir checks it, given the group (fchown) and then perm (fchmod): the
// group is the named one before any group bit is set, and nothing is done by name, so a folder
// swapped in at the name after the open is never given the group. A setgid bit the folder takes
// from the one above is kept, as Mkdir keeps it, and the call sets none of its own. The system's
// refusal of the group, as a group this account left since the check, is answered matching
// fs.ErrPermission, naming the group, and the folder made is left with the owner's bits alone.
// After the fchown the group is read back from the handle (fstat), and any other gid, as a mount
// that answers nil to a chown it does not make leaves, is refused with ErrOutside, naming it, the
// folder left with the owner's bits alone. On Linux a folder whose handle carries a POSIX access
// list or a default one (system.posix_acl_access or system.posix_acl_default, read by fgetxattr),
// as one made takes from a default list on the folder above, is refused with ErrOutside before it
// is given the group or any group bit: a list may name an account the mode does not, the mode's
// group bits are then its mask, and a default list reaches what is made in the folder. On Linux a
// folder whose handle carries an NFSv4 list (system.nfs4_acl) or a CIFS one (system.cifs_acl),
// which confine does not read, is refused the same way, with ErrUnreadList, which matches
// ErrOutside: such a mount answers a list for every folder, so MkdirGroup makes no folder for a
// group there. Other Unix systems are taken as they are: confine reads no NFSv4 or macOS list
// there, and such a list is the caller's layout.
// On Windows each folder is made by one call with the owner-only list Mkdir makes and one entry
// more, for the group's SID: read, list and traverse for 0o750, traverse alone for 0o710. The
// entry is inherited by nothing the folder holds, so what is made in it has the owner-only list
// alone: the caller gives the group what it needs inside, as a socket file, itself. The list is
// read back from the make's own handle, as Mkdir reads its own, and a folder with any other is
// refused with ErrOutside. A volume that keeps no access lists is refused with ErrNoAccessList, as
// Mkdir refuses it.
//
// Every folder MkdirGroup makes gets the group and perm. A folder already there above the last is
// taken as Mkdir takes it: it is the caller's layout, and every folder above the last must let the
// group search, or the group reaches nothing; this call changes none. The last folder, when it is
// there already, is taken only when it is this account's and already as this call would make it:
// on Unix in the group, its mode perm exactly (a setgid bit aside), on Linux with no POSIX, NFSv4
// or CIFS list either, and on Windows with exactly the owner-only list and the group's one entry. Any other is
// refused with ErrOutside, and is
// never given the group, a mode or a list.
//
// A refusal is an *fs.PathError naming, slash-separated, the component it stopped at, or name
// where it is refused before any component is walked.
func MkdirGroup(root *os.Root, name, group string, perm fs.FileMode) (*os.Root, error) {
	if err := clean(name); err != nil {
		return nil, err
	}
	refuse := func(err error) error { return &fs.PathError{Op: "mkdir", Path: filepath.ToSlash(name), Err: err} }
	if name == "." {
		return nil, refuse(fmt.Errorf("MkdirGroup names a folder to make, and . is the root itself: %w", fs.ErrInvalid))
	}
	if perm != 0o750 && perm != 0o710 {
		return nil, refuse(fmt.Errorf("the mode %v is neither 0o750 nor 0o710, the two a folder one group reaches is made with: %w", perm, fs.ErrInvalid))
	}
	m, err := lookupGroup(group)
	if err != nil {
		return nil, refuse(err)
	}
	return mkdirGroup(root, name, m, perm, func(string) {}, false)
}

// mkdirGroup is MkdirGroup past its checks, for m's group, calling reached at each step, so a test
// of this package swaps there; listless is mkdir's.
func mkdirGroup(root *os.Root, name string, m *member, perm fs.FileMode, reached func(string), listless bool) (*os.Root, error) {
	return mkdirWalk(root, name, walk{perm: perm, kind: grouped, group: m, last: filepath.ToSlash(name), reached: reached, listless: listless})
}

// lookupGroup is the group named name, by os/user.LookupGroup, as this account is in it
// (memberOf): a name no group has matches fs.ErrNotExist, a group this account is not in
// fs.ErrPermission.
func lookupGroup(name string) (*member, error) {
	g, err := user.LookupGroup(name)
	switch {
	case unknownGroup(err):
		return nil, fmt.Errorf("no group is named %q: %w: %w", name, fs.ErrNotExist, err)
	case err != nil:
		return nil, fmt.Errorf("the group %q could not be looked up: %w", name, err)
	}
	return memberOf(g)
}

// unknownGroup is whether err is LookupGroup's answer for a name no group has.
func unknownGroup(err error) bool {
	if _, ok := errors.AsType[user.UnknownGroupError](err); ok {
		return true
	}
	return err != nil && noneMapped(err)
}

// groupMade gives f, the folder this call made at at, opened and checked, to w's group where w has
// one (folderGroup), reaching stepGroupOpened first.
func groupMade(f *os.File, at string, w walk) error {
	if w.group == nil {
		return nil
	}
	w.reached(stepGroupOpened)
	return folderGroup(f, at, w)
}

// lastHeld refuses f, the folder that was already at at, with ErrOutside where at is w's last and w
// has a group, unless it is already as MkdirGroup would make it (groupHeld) and holds no access
// list (noList), which refuses it with ErrOutside or ErrUnreadList.
func lastHeld(f *os.File, held fs.FileInfo, at string, w walk) error {
	if w.group == nil || at != w.last {
		return nil
	}
	ok, err := groupHeld(f, held, w.group, w.perm)
	if err == nil && !ok {
		err = &fs.PathError{Op: opWalk, Path: at, Err: fmt.Errorf("the folder there already is not this account's in the group %q with the mode %v alone, as MkdirGroup takes the last folder, and nothing was done to it: %w", w.group.name, w.perm, ErrOutside)}
	}
	if err == nil {
		err = noList(f, at)
	}
	return err
}
