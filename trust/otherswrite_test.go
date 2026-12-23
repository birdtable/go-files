package trust

import (
	"errors"
	"io/fs"
	"os"
	"slices"
	"strings"
	"testing"
)

// letIn is one thing OthersWrite is to answer: its fix, with no path, and words Observed holds.
type letIn struct {
	fix  Fix
	says string
}

// wantOthers fails t unless got and err, OthersWrite's answer for a file of the name path, are the
// yes of want, one for each in its order, or no where want is empty.
func wantOthers(t *testing.T, name, path string, got []*Unsafe, err error, want ...letIn) {
	t.Helper()
	same := slices.EqualFunc(got, want, func(u *Unsafe, w letIn) bool {
		steps, ok := u.Fix.Commands()
		return errors.Is(u, ErrOthersWrite) && u.Path == path && u.Fix == w.fix && strings.Contains(u.Observed, w.says) && !ok && len(steps) == 0
	})
	if err == nil && same {
		return
	}
	t.Errorf("%s: %d found and the error %v, and want %+v at %s, each ErrOthersWrite with no steps, and no error", name, len(got), err, want, path)
	for _, u := range got {
		t.Errorf("%s: found %+v", name, *u)
	}
}

// What it costs when this fails: a program that asks who can write its folder is told none where
// the group, everyone or an account a list names can, or is told of the first alone and mends that,
// or is told another account can where none can and refuses a folder that is safe.
func TestOthersWriteAnswersEachThingThatLetsAnotherAccountWrite(t *testing.T) {
	t.Parallel()
	f := anyFile(t)
	const write = macWriteData
	mode := func(says string) letIn { return letIn{Fix{Clear: 0o022}, "can be written by " + says} }
	revoke := func(who string) letIn { return letIn{Fix{Revoke: who}, who} }
	with := func(n node, set func(*node)) node { set(&n); return n }
	onlyInherit := allowMac(someGUID, write)
	onlyInherit.flags |= macOnlyInherit
	unknown := macACE{who: otherID, flags: 3, rights: write}
	for _, c := range []struct {
		name string
		n    node
		want []letIn
	}{
		{"a folder its owner alone may write", dir(meID, 0o755), nil},
		{"another account's folder, that account alone writing it", dir(otherID, 0o700), nil},
		{"a folder its group may write", dir(meID, 0o775), []letIn{mode("its group")}},
		{"a file others may write", file(meID, 0o602), []letIn{mode("others")}},
		{"root's sticky folder", dir(rootID, 0o1777), []letIn{mode("its group and others")}},
		{"a private folder on a disk mounted nosuid and noexec", with(dir(meID, 0o700), func(n *node) { n.fsType, n.nosuid, n.noexec = 0xEF53, true, true }), nil},

		{"a list beside a clean mode", listedAs(dir(meID, 0o700), allowMac(someGUID, write)), []letIn{revoke(someGUID)}},
		{"two accounts of a list", listedAs(dir(meID, 0o700), allowMac(someGUID, write), allowMac(otherID, write)), []letIn{revoke(someGUID), revoke(otherID)}},
		{"one account's two entries", listedAs(dir(meID, 0o700), allowMac(otherID, write), allowMac(otherID, macDelete)), []letIn{revoke(otherID)}},
		{"a mode with a list", listedAs(dir(meID, 0o775), allowMac(otherID, write)), []letIn{mode("its group"), revoke(otherID)}},
		{"a list of the owner's, root's, a deny, a read and one for what is made in it", listedAs(dir(meID, 0o700),
			allowMac(meID, write), allowMac(rootID, write), denyMac(otherID, write), allowMac(otherID, macReadData), onlyInherit), nil},
		{"an entry of a kind not read beside one that lets another write", listedAs(dir(meID, 0o700), unknown, allowMac(someGUID, write)), []letIn{revoke(someGUID)}},
		{"a list read in part, what was read letting another write", with(listedAs(dir(meID, 0o700), allowMac(someGUID, write)), func(n *node) { n.macUnread = "the rest" }), []letIn{revoke(someGUID)}},

		{"an NFSv4 list's account", nfs4List(dir(meID, 0o700), xdr(nfsACE{nfsAllow, 0, 0x1f01ff, "OWNER@"}, nfsACE{nfsAllow, 0, 0x2, alice})), []letIn{revoke("nfs4:" + alice)}},
		{"an NFSv4 list a server makes from the mode", nfs4List(dir(meID, 0o755), xdr(nfsACE{nfsAllow, 0, 0x1f01ff, "OWNER@"}, nfsACE{nfsAllow, nfsGroupWho, 0x1200a9, "GROUP@"})), nil},

		{"a mode, its list not read", with(dir(meID, 0o777), func(n *node) { n.macUnread = "no reader" }), []letIn{mode("its group and others")}},
		{"a mode, its NFS list not shown", with(dir(meID, 0o770), func(n *node) { n.nfsUnshown = true }), []letIn{mode("its group")}},
		{"a mode, its ZFS list not read", with(dir(meID, 0o770), func(n *node) { n.fsType, n.zfsList = zfsMagic, true }), []letIn{mode("its group")}},

		{"a Windows folder of its owner's, root's and one denied", winDir(userSID, allow(userSID, full, 0), allow("S-1-5-18", full, 0), deny(evilSID, full), allow(evilSID, full, inheritOnly)), nil},
		{"two accounts of a Windows list", winDir(userSID, allow(evilSID, full, 0), allow(authed, 0x4, 0)), []letIn{revoke(evilSID), revoke(authed)}},
		{"a Windows entry of a type not read beside one that lets another write", winFile(userSID, ace{typ: 9, mask: full, sid: evilSID}, allow(authed, full, 0)), []letIn{revoke(authed)}},
		{"a null Windows list", node{owner: userSID, dacl: &dacl{null: true}}, []letIn{{Fix{Reset: true}, "null access list"}}},
	} {
		got, err := othersWrite(f, heldHost(c.n, nil))
		wantOthers(t, c.name, f.Name(), got, err, c.want...)
	}

	h := heldHost(winFile("S-1-5-18", allow(userSID, full, 0)), nil)
	h.opener = userSID
	got, err := othersWrite(f, h)
	wantOthers(t, "a Windows file of SYSTEM's this process's own account may write", f.Name(), got, err)

	h = heldHost(dir(meID, 0o777), nil)
	h.stat = func(*os.File) (node, error) { return dir(meID, 0o777), fs.ErrPermission }
	got, err = othersWrite(f, h)
	wantOthers(t, "a mode, the read of its list failing", f.Name(), got, err, mode("its group and others"))
}

// What it costs when this fails: a program takes a list nobody read, a mount that makes its modes
// up, or a file already closed for one no other account can write, and trusts what it holds; or
// takes a doubt for a yes, by ErrOthersWrite, and mends what it never read.
func TestWhatOthersWriteCannotReadIsAnErrorNeverNone(t *testing.T) {
	t.Parallel()
	f := anyFile(t)
	unreadable := errors.New("its list cannot be read")
	with := func(n node, set func(*node)) node { set(&n); return n }
	for _, c := range []struct {
		name string
		n    node
		err  error
		want error
	}{
		{"no fact read", node{}, fs.ErrClosed, fs.ErrClosed},
		{"a list whose read fails", dir(meID, 0o700), unreadable, unreadable},
		{"a name replaced at each try", dir(meID, 0o700), errMoved, ErrReplaced},
		{"a list no reader is for", with(dir(meID, 0o700), func(n *node) { n.macUnread = "no reader" }), nil, errors.ErrUnsupported},
		{"an entry of a kind not read", listedAs(dir(meID, 0o700), macACE{who: otherID, flags: 3, rights: macWriteData}), nil, errors.ErrUnsupported},
		{"a Windows entry of a type not read", winDir(userSID, ace{typ: 9, mask: full, sid: evilSID}), nil, errors.ErrUnsupported},
		{"an NFS mount that shows no list", with(dir(meID, 0o700), func(n *node) { n.nfsUnshown = true }), nil, errors.ErrUnsupported},
		{"a ZFS list", with(dir(meID, 0o700), func(n *node) { n.fsType, n.zfsList = zfsMagic, true }), nil, errors.ErrUnsupported},
		{"a volume that ignores owners", with(dir(meID, 0o777), func(n *node) { n.ownersIgnored = "/Volumes/x" }), nil, ErrOwnersIgnored},
		{"a mount that makes its modes up, as CIFS", with(dir(meID, 0o777), func(n *node) { n.fsType = 0xFF534D42 }), nil, ErrMount},
		{"a mount of another account's", with(dir(meID, 0o777), func(n *node) { n.mounter, n.mountedOn = otherID, "/mnt/x" }), nil, ErrNotOwners},
		{"a link", link(meID), nil, ErrNotPlain},
	} {
		h := heldHost(c.n, nil)
		h.stat = func(*os.File) (node, error) { return c.n, c.err }
		got, err := othersWrite(f, h)
		if got != nil || !errors.Is(err, c.want) || errors.Is(err, ErrOthersWrite) {
			t.Errorf("%s: %v, %v, and want none and an error matching %v, not ErrOthersWrite", c.name, got, err, c.want)
		}
	}

	h := heldHost(winDir(evilSID, allow(userSID, full, 0)), nil)
	h.broken = refuse("", "this account cannot be read", Fix{}, nil)
	if got, err := othersWrite(f, h); got != nil || !errors.Is(err, h.broken) {
		t.Errorf("this account's SID not read: %v, %v, and want none and its error", got, err)
	}
	if got, err := OthersWrite(nil); got != nil || !errors.Is(err, os.ErrInvalid) {
		t.Errorf("a nil file: %v, %v, and want none and os.ErrInvalid", got, err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	if got, err := OthersWrite(f); got != nil || err == nil {
		t.Errorf("a closed file: %v, %v, and want none and an error", got, err)
	}
}

// What it costs when this fails: a person sets the path of a fix for the top of a Windows volume
// and runs it, which changes who can write every name on the volume.
func TestOthersWriteGivesNoFixAtTheTopOfAWindowsVolume(t *testing.T) {
	t.Parallel()
	f := anyFile(t)
	n := winDir(installer, allow(authed, 0x4, 0), allow(evilSID, full, 0))
	untold := errors.New("no final path")
	for _, c := range []struct {
		name string
		top  bool
		err  error
		says string
	}{
		{"the top", true, nil, "it is the top of a volume, so no fix is given"},
		{"a folder that cannot be told from the top", false, untold, "cannot be told: " + untold.Error()},
	} {
		h := heldHost(n, nil)
		h.root = append(h.root, installer)
		h.top = func(*os.File) (bool, error) { return c.top, c.err }
		got, err := othersWrite(f, h)
		wantOthers(t, c.name, f.Name(), got, err, letIn{Fix{}, c.says}, letIn{Fix{}, c.says})
	}
}

// What it costs when this fails: a program takes a folder on rclone's or sshfs's allow_other mount,
// a macOS share or a Windows disk of FAT for one no other account can write, by an owner, a mode or
// a list the server or the system made up, where every account writes it; or refuses each FUSE
// mount and disk whose modes and lists are kept.
func TestOthersWriteOfAMountWhoseModesOrListsAreMadeUpIsUnread(t *testing.T) {
	t.Parallel()
	f := anyFile(t)
	const mounts = `41 22 0:52 / /home/x rw,nosuid,nodev,relatime shared:30 master:2 - fuse.sshfs a@b:/ rw,user_id=1000,group_id=1000,allow_other
42 22 0:53 / /mnt/r rw,relatime - fuse.rclone r: rw,user_id=0,group_id=0,allow_other
43 22 0:54 / /mnt/held rw,relatime - fuse.sshfs a@b:/ rw,user_id=1000,group_id=1000,default_permissions,allow_other
44 22 0:55 / /mnt/own rw,relatime - fuse.sshfs a@b:/ rw,user_id=1000,group_id=1000
45 22 0:56 / /mnt/cut rw,relatime fuse
`
	const owner = "uid:1000"
	fuse := func(dev string, perm fs.FileMode) node {
		n, err := mounterOf(dir(owner, perm), f.Name(), dev, []byte(mounts), nil)
		if err != nil {
			t.Fatal(err)
		}
		n.fsType = fuseMagic
		return n
	}
	mac := func(kind string, perm fs.FileMode) node {
		n := dir(meID, perm)
		n.mounter, n.mountedOn, n.served = meID, "/Volumes/x", macServed(kind)
		return n
	}
	keeps := func(yes bool, err error) func(*os.File) (bool, error) {
		return func(*os.File) (bool, error) { return yes, err }
	}
	windows := winDir(userSID, allow(userSID, full, 0))
	for _, c := range []struct {
		name  string
		n     node
		lists func(*os.File) (bool, error)
		says  string // what the refusal holds, or "" for judged, and none found
	}{
		{"sshfs's allow_other, the owner's own mount", fuse("0:52", 0o755), nil, openServer},
		{"the same, a mode that lets all write", fuse("0:52", 0o777), nil, openServer},
		{"rclone's allow_other, root's mount", fuse("0:53", 0o755), nil, openServer},
		{"a mount whose options are not read", fuse("0:56", 0o755), nil, optionsUnread},
		{"allow_other with default_permissions", fuse("0:54", 0o755), nil, ""},
		{"a mount its mounter alone reaches", fuse("0:55", 0o755), nil, ""},
		{"macOS, smbfs", mac("smbfs", 0o755), nil, `of type "smbfs"`},
		{"macOS, smbfs, a mode that lets all write", mac("smbfs", 0o777), nil, `of type "smbfs"`},
		{"macOS, a type not told", mac("", 0o755), nil, `of type ""`},
		{"macOS, apfs", mac("apfs", 0o755), nil, ""},
		{"macOS, hfs", mac("hfs", 0o755), nil, ""},
		{"Windows, a volume that keeps no lists", windows, keeps(false, nil), "keeps no access lists"},
		{"Windows, a volume that will not say", windows, keeps(false, errors.New("not told")), "will not say whether it keeps access lists: not told"},
		{"Windows, a volume that keeps lists", windows, keeps(true, nil), ""},
	} {
		h := heldHost(c.n, nil)
		if c.lists != nil {
			h.lists = c.lists
		}
		got, err := othersWrite(f, h)
		if c.says == "" {
			wantOthers(t, c.name, f.Name(), got, err)
			continue
		}
		if got != nil || !errors.Is(err, ErrMount) || errors.Is(err, ErrOthersWrite) || !strings.Contains(err.Error(), c.says) {
			t.Errorf("%s: %v, %v, and want none and an error matching ErrMount, not ErrOthersWrite, that says %q", c.name, got, err, c.says)
		}
	}
}

// What it costs when this fails: on Windows a program takes a file that Everyone, Users or another
// group owns for one no other account can write, where each account of the group can; or refuses
// what SYSTEM, a service's account or this process's own account owns; or takes an owner the system
// does not know for one account.
func TestOthersWriteTellsAGroupThatOwnsAWindowsFileFromOneAccount(t *testing.T) {
	t.Parallel()
	f := anyFile(t)
	const everyone, users, localService, networkService = "S-1-1-0", "S-1-5-32-545", "S-1-5-19", "S-1-5-20"
	const service, allServices = "S-1-5-80-1-2-3-4-5", "S-1-5-80-0"
	unknown := errors.New("no such account")
	asked := func(yes bool, err error) func(string) (bool, error) {
		return func(string) (bool, error) { return yes, err }
	}
	never := func(sid string) (bool, error) {
		t.Errorf("the system is asked what %s is, which is known", sid)
		return false, nil
	}
	owns := func(who string) letIn { return letIn{Fix{}, "is owned by " + who + ", a group"} }
	revoke := func(who string) letIn { return letIn{Fix{Revoke: who}, who} }
	for _, c := range []struct {
		name  string
		n     node
		group func(string) (bool, error)
		want  []letIn
		fails error
	}{
		{"Everyone's, with Everyone's entry", winDir(everyone, allow(everyone, full, 0)), never, []letIn{owns(everyone), revoke(everyone)}, nil},
		{"Users', with Users' entry", winFile(users, allow(users, full, 0)), never, []letIn{owns(users), revoke(users)}, nil},
		{"Authenticated Users', with no entry of theirs", winDir(authed, allow(userSID, 0x1, 0)), never, []letIn{owns(authed)}, nil},
		{"a group's the system tells, beside another's entry", winDir(evilSID, allow(evilSID, full, 0), allow(authed, full, 0)), asked(true, nil), []letIn{owns(evilSID), revoke(evilSID), revoke(authed)}, nil},
		{"one account's the system tells", winDir(evilSID, allow(evilSID, full, 0)), asked(false, nil), nil, nil},
		{"SYSTEM's", winDir("S-1-5-18", allow("S-1-5-18", full, 0)), never, nil, nil},
		{"LOCAL SERVICE's", winDir(localService, allow(localService, full, 0)), never, nil, nil},
		{"NETWORK SERVICE's", winDir(networkService, allow(networkService, full, 0)), never, nil, nil},
		{"one service's own", winDir(service, allow(service, full, 0)), never, nil, nil},
		{"ALL SERVICES', a group", winDir(allServices, allow(allServices, full, 0)), asked(true, nil), []letIn{owns(allServices), revoke(allServices)}, nil},
		{"this process's own account's", winDir(userSID, allow(userSID, full, 0)), never, nil, nil},
		{"an owner not told, no other let in", winDir(evilSID, allow(evilSID, full, 0)), asked(false, unknown), nil, unknown},
		{"an owner not told, beside another's entry", winDir(evilSID, allow(authed, full, 0)), asked(false, unknown), []letIn{revoke(authed)}, nil},
	} {
		h := heldHost(c.n, nil)
		h.opener, h.group = userSID, c.group
		got, err := othersWrite(f, h)
		if c.fails == nil {
			wantOthers(t, c.name, f.Name(), got, err, c.want...)
		} else if got != nil || !errors.Is(err, c.fails) || errors.Is(err, ErrOthersWrite) {
			t.Errorf("%s: %v, %v, and want none and an error matching %v, not ErrOthersWrite", c.name, got, err, c.fails)
		}
	}
}
