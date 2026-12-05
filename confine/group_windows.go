package confine

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/user"

	"golang.org/x/sys/windows"

	"github.com/birdtable/go-files/internal/winapi"
)

// member is a group MkdirGroup gives a folder to: its name, as given, and its SID.
type member struct {
	name string
	sid  *windows.SID
}

// memberOf is g as a member, where this account's token holds g's SID enabled
// (CheckTokenMembership): a group the token lacks, or holds for denial alone, is refused, matching
// fs.ErrPermission and naming the group, as Unix refuses one this account is not in.
func memberOf(g *user.Group) (*member, error) {
	sid, err := windows.StringToSid(g.Gid)
	if err != nil {
		return nil, fmt.Errorf("the group %q has the SID %q, which could not be read: %w", g.Name, g.Gid, err)
	}
	in, err := windows.Token(0).IsMember(sid)
	if err != nil {
		return nil, err
	}
	if !in {
		return nil, fmt.Errorf("this account is not in the group %q (%s), so it gives no folder to it: %w", g.Name, g.Gid, fs.ErrPermission)
	}
	return &member{name: g.Name, sid: sid}, nil
}

// noneMapped is whether err is LookupAccountName's for a name no account has, which LookupGroup
// answers as it is.
func noneMapped(err error) bool { return errors.Is(err, windows.ERROR_NONE_MAPPED) }

// folderGroup is nothing: the folder was made with the group's entry (newFolderHeld), and
// listedAs held it to that list.
func folderGroup(*os.File, string, walk) error { return nil }

// noPosixList is nothing: a folder's list here is read whole, by groupHeld for the last folder
// there already and by listedAs for one made.
func noPosixList(*os.File, string) error { return nil }

// groupRights is the group's entry's rights for perm: read, list and traverse, as Windows' read and
// execute, for 0o750; traverse alone for 0o710.
func groupRights(perm fs.FileMode) uint32 {
	if perm == 0o710 {
		return windows.FILE_TRAVERSE | windows.SYNCHRONIZE
	}
	return windows.FILE_LIST_DIRECTORY | windows.FILE_READ_EA | windows.FILE_TRAVERSE | windows.FILE_READ_ATTRIBUTES | windows.READ_CONTROL | windows.SYNCHRONIZE
}

// groupHeld is whether the folder open at f, read from its handle, is as MkdirGroup makes one for
// m and perm: this account's, with exactly the owner-only list and m's one entry of groupRights
// (winapi.Grouped).
func groupHeld(f *os.File, _ fs.FileInfo, m *member, perm fs.FileMode) (bool, error) {
	return winapi.Grouped(windows.Handle(f.Fd()), m.sid, groupRights(perm))
}
