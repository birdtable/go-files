package confine

import (
	"errors"
	"io/fs"
	"os"
	"os/user"
	"path/filepath"
	"slices"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

// groupNamed is the name of the well-known group whose SID is sid, or "" where it has none here.
func groupNamed(sid string) string {
	g, err := user.LookupGroupId(sid)
	if err != nil {
		return ""
	}
	return g.Name
}

// heldGroup is the name of Users (S-1-5-32-545), a group this account's token holds enabled, or ""
// where it has no name here (noneFound).
func heldGroup(t *testing.T) string {
	t.Helper()
	name := groupNamed("S-1-5-32-545")
	if name == "" {
		noneFound(t, "name for Users, a group this account is in")
	}
	return name
}

// outsideGroup is the name of Guests (S-1-5-32-546), a group this account's token does not hold, or
// of Backup Operators (S-1-5-32-551) where it does; "" where neither is named or both are held
// (noneFound).
func outsideGroup(t *testing.T) string {
	t.Helper()
	for _, s := range []string{"S-1-5-32-546", "S-1-5-32-551"} {
		sid, err := windows.StringToSid(s)
		if err != nil {
			t.Fatal(err)
		}
		in, err := windows.Token(0).IsMember(sid)
		if err != nil {
			t.Fatal(err)
		}
		if name := groupNamed(s); name != "" && !in {
			return name
		}
	}
	noneFound(t, "group this account is not in")
	return ""
}

// stateOf is the owner and access list of the folder at path, as SDDL.
func stateOf(t *testing.T, path string) string {
	t.Helper()
	sd, err := namedSecurityInfo(path, windows.OWNER_SECURITY_INFORMATION|windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		t.Fatalf("read the access list of %s: %v", path, err)
	}
	return sd.String()
}

// groupMask is the rights the group's entry grants for perm, written out here and not taken from
// the code held: read, list and traverse for 0o750, traverse alone for 0o710.
func groupMask(perm fs.FileMode) windows.ACCESS_MASK {
	if perm == 0o710 {
		return windows.FILE_TRAVERSE | windows.SYNCHRONIZE // 0x100020
	}
	return windows.FILE_LIST_DIRECTORY | windows.FILE_READ_EA | windows.FILE_TRAVERSE | windows.FILE_READ_ATTRIBUTES | windows.READ_CONTROL | windows.SYNCHRONIZE // 0x1200a9
}

// wantGrouped fails t unless the folder at path is this account's, with a protected list of exactly
// three entries: every right to SYSTEM and then to this account, each inherited by all the folder
// holds, and then groupMask(perm) to the group named group, inherited by nothing.
//
//nolint:gosec // G103: an entry's SID starts at SidStart, as the system lays it out
func wantGrouped(t *testing.T, path, group string, perm fs.FileMode) {
	t.Helper()
	sd, err := namedSecurityInfo(path, windows.OWNER_SECURITY_INFORMATION|windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		t.Fatalf("read the access list of %s: %v", path, err)
	}
	owner, _, err := sd.Owner()
	if err != nil {
		t.Fatal(err)
	}
	control, _, err := sd.Control()
	if err != nil {
		t.Fatal(err)
	}
	dacl, _, err := sd.DACL()
	if err != nil || dacl == nil {
		t.Fatalf("%s has no access list (%v), which lets every account in", path, err)
	}
	var got []entry
	for i := range uint32(dacl.AceCount) {
		var ace *windows.ACCESS_ALLOWED_ACE
		if err := windows.GetAce(dacl, i, &ace); err != nil {
			t.Fatal(err)
		}
		got = append(got, entry{ace.Header.AceType, ace.Header.AceFlags, ace.Mask, (*windows.SID)(unsafe.Pointer(&ace.SidStart)).String()})
	}
	u, err := windows.GetCurrentThreadEffectiveToken().GetTokenUser()
	if err != nil {
		t.Fatal(err)
	}
	g, err := user.LookupGroup(group)
	if err != nil {
		t.Fatal(err)
	}
	me := u.User.Sid.String()
	const oici = windows.OBJECT_INHERIT_ACE | windows.CONTAINER_INHERIT_ACE
	want := []entry{
		{windows.ACCESS_ALLOWED_ACE_TYPE, oici, fileAll, "S-1-5-18"},
		{windows.ACCESS_ALLOWED_ACE_TYPE, oici, fileAll, me},
		{windows.ACCESS_ALLOWED_ACE_TYPE, 0, groupMask(perm), g.Gid},
	}
	protected := control&windows.SE_DACL_PROTECTED != 0
	if owner.String() != me || !protected || !slices.Equal(got, want) {
		t.Errorf("%s: owner %s, protected %v, list %+v; want owner %s, protected, list %+v", path, owner, protected, got, me, want)
	}
}

// A folder MkdirGroup made, listed before it is judged D:(A;OICI;FA;;;WD), every right to
// Everyone, is refused with ErrOutside: its list is read back from the make's own handle, and is
// not the owner-only one and the group's entry. With no swap, the folder answered has exactly
// that list, for 0o750 and for 0o710.
//
// What it costs when this fails: a folder open to Everyone is answered as the one MkdirGroup made
// for a group, and a socket the caller puts in it is reached by every account.
func TestMkdirGroupReadsTheListBackFromTheMakesHandle(t *testing.T) {
	t.Parallel()
	g := heldGroup(t)
	if g == "" {
		return
	}
	m, err := lookupGroup(g)
	if err != nil {
		t.Fatal(err)
	}
	for _, perm := range []fs.FileMode{0o750, 0o710} {
		for _, swap := range []bool{true, false} {
			dir := t.TempDir()
			made := filepath.Join(dir, "new")
			done := false
			r, err := mkdirGroup(rootAt(t, dir), "new", m, perm, func(step string) {
				if step != stepMadeFolder || done || !swap {
					return
				}
				done = true
				sd, err := securityFromString("D:(A;OICI;FA;;;WD)")
				if err != nil {
					t.Fatal(err)
				}
				dacl, _, err := sd.DACL()
				if err != nil {
					t.Fatal(err)
				}
				if err := windows.SetNamedSecurityInfo(made, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION, nil, nil, dacl, nil); err != nil {
					t.Fatalf("list the folder made for Everyone: %v", err)
				}
			}, false)
			if err == nil {
				err = r.Close()
				if swap {
					t.Errorf("%v: a folder listed for Everyone before it is judged was answered, and want ErrOutside", perm)
				}
			}
			if !swap {
				if err != nil {
					t.Fatalf("%v, the control: %v, and want it made", perm, err)
				}
				wantGrouped(t, made, g, perm)
				continue
			}
			if !done || !errors.Is(err, ErrOutside) {
				t.Errorf("%v: a folder listed for Everyone before it is judged (reached %v): %v, and want ErrOutside", perm, done, err)
			}
			if _, err := os.Lstat(made); err != nil {
				t.Errorf("%v: the folder refused is gone (%v), and want it left at the name", perm, err)
			}
		}
	}
}
