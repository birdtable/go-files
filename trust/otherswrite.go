package trust

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"slices"
	"strings"
)

// OthersWrite is what lets an account besides the owner and root write the open file or folder f,
// or change its mode or list: f alone, on its handle, and no folder above it. One *Unsafe or more
// is yes; none, with a nil error, is no; and an error, with none, is unread: who can write f is not
// known, and it is never to be taken for no.
//
// It reads the mode bits on Unix, and beside them the access list on macOS and the list an NFSv4
// server shows on Linux; a Linux POSIX list gives no more than the group bits, its mask, let it. On
// Windows it reads the access list alone. On another Unix no list is read, so there it is yes by the
// mode, or unread. Unread too are a nil or closed file; a link's mode; a list that cannot be read,
// that an NFS mount cannot show, or that holds an entry of a type trust does not read, the last two
// matching errors.ErrUnsupported; an owner of a Windows list the system cannot tell from a group;
// and a mount whose owners, modes or lists may be made up, matching ErrMount or ErrNotOwners: CIFS
// and 9p; a FUSE mount with allow_other and no default_permissions, whoever made it, or another
// account's; a macOS volume of a type other than apfs and hfs, or that ignores ownership; a Windows
// volume that keeps no lists or will not say. A yes the mode gives stands where the list alone is
// unread.
//
// Each *Unsafe is one thing that lets another write: the mode's group and others bits, one account or
// group of a list, or, with no Fix, a group that owns f on Windows, everyone in which may change the
// list, root's owners aside. It matches ErrOthersWrite, Observed says it in words, and Fix is its
// mend with no Path: a Fix acts by a name, and f is judged by its handle, so the caller, who knows
// the name it opened, sets Fix.Path, and until then Fix.Commands gives no steps. Path is the call
// that judges a name and gives its Fix. The top of a Windows volume has no Fix, as one would change
// the whole volume. The mend of a folder that is meant to be shared, as /tmp, closes it to others.
//
//	f, err := os.Open(dir)
//	// ...
//	found, err := trust.OthersWrite(f)
//	if err != nil {
//		return err // not known, which is not no
//	}
//	for _, u := range found {
//		u.Fix.Path = dir
//		steps, ok := u.Fix.Commands()
//		// say u.Observed, and the steps where ok
//	}
//
// It leaves out: the folders above f, where who can write one can put another folder at f's name
// (Path judges those); who owns f, who can always write it or change its mode (OwnerOf gives the
// owner, Held and Path judge it); whether f's group is this account's alone, as a group that can
// write is yes whoever is in it (GroupOf and OwnGroup tell); on Linux whether a group write bit is a
// list's mask, so yes may stand for one named account, or for none; what is inside a folder; and the
// accounts the system lets past every mode and list. On Windows this process's own account is no
// other, as in ReadOwned.
func OthersWrite(f *os.File) ([]*Unsafe, error) { return othersWrite(f, local()) }

// othersWrite is OthersWrite on the host h.
func othersWrite(f *os.File, h host) ([]*Unsafe, error) {
	if f == nil {
		return nil, fmt.Errorf("who can write a nil file: %w", os.ErrInvalid)
	}
	path := f.Name()
	n, err := statWhole(f, h)
	if err != nil && n.owner == "" { // no fact was read
		return nil, fmt.Errorf("who can write %s: %w", path, err)
	}
	if err := madeUp(n, path, f, h); err != nil {
		return nil, err
	}
	var found []*Unsafe
	if n.dacl == nil {
		if u, ok := errors.AsType[*Unsafe](othersMode(n, path, false)); ok {
			found = append(found, u)
		}
	}
	if err == nil {
		err = h.broken
	}
	if err == nil {
		var listed []*Unsafe
		listed, err = othersListed(n, path, h)
		found = append(found, listed...)
	}
	if err != nil && len(found) == 0 {
		return nil, fmt.Errorf("who can write %s: %w", path, err)
	}
	noPath(found, n, f, h)
	return found, nil
}

// madeUp is why n's owner and mode say nothing of who can write it, or nil: ReadOwned's rules of a
// mount, but for nosuid and noexec, whose modes are real, and for a ZFS list, which is one unread;
// what n.served says; and a Windows volume that keeps no lists, or will not say.
func madeUp(n node, path string, f *os.File, h host) error {
	if n.dacl != nil {
		keeps, err := h.lists(f)
		if err != nil {
			return refuse(path, path+" is on a volume that will not say whether it keeps access lists: "+err.Error(), Fix{}, ErrMount)
		}
		if !keeps {
			return refuse(path, path+" is on a volume that keeps no access lists, so the one it shows is made up", Fix{}, ErrMount)
		}
	}
	if n.served != "" {
		return refuse(path, path+" is on a file system "+n.served, Fix{}, ErrMount)
	}
	n.nosuid, n.noexec, n.zfsList = false, false, false
	if n.ownersIgnored != "" {
		return ignoresOwners(n, path)
	}
	if why := plainRefused(n, Who{}, h); why != "" {
		return refuse(path, path+" is on a file system "+why, Fix{}, ErrMount)
	}
	if n.mounter != "" && n.mounter != n.owner && !slices.Contains(h.root, n.mounter) {
		return mountedBy(n, path)
	}
	if n.dacl == nil && n.typ == fs.ModeSymlink {
		return refuse(path, path+" is a link, whose mode says nothing of who can write it", Fix{}, ErrNotPlain)
	}
	return nil
}

// groupOwns is whether n's owner, a Windows list's, is a group, everyone in which holds an owner's
// right to change the list. Not asked of the system: this account, root's owners, and LOCAL SERVICE,
// NETWORK SERVICE and one service's own SID, accounts it calls groups, are no group here; Everyone,
// Authenticated Users and the built-in groups are. An error is an owner the system cannot tell.
func groupOwns(n node, h host) (bool, error) {
	switch o := n.owner; {
	case n.dacl == nil, o == h.opener, slices.Contains(h.root, o), o == "S-1-5-19", o == "S-1-5-20", oneService(o):
		return false, nil
	case o == "S-1-1-0", o == "S-1-5-11", strings.HasPrefix(o, "S-1-5-32-"):
		return true, nil
	default:
		return h.group(o)
	}
}

// oneService is whether sid is one service's own, NT SERVICE\<name>: S-1-5-80 and the five numbers of
// its name's hash. S-1-5-80-0 is ALL SERVICES, a group.
func oneService(sid string) bool {
	hash, ok := strings.CutPrefix(sid, "S-1-5-80-")
	return ok && strings.Count(hash, "-") == 4
}

// othersListed is a group that owns n, and each account and group n's lists let write it, by
// ReadOwned's judge, asked again with the entries of those found taken out until it passes. An error,
// with none found, is what of the owner or the lists was not read.
func othersListed(n node, path string, h host) ([]*Unsafe, error) {
	var found []*Unsafe
	owner := n.owner
	group, untold := groupOwns(n, h)
	if group {
		found = append(found, refuse(path, path+" is owned by "+owner+", a group, and everyone in it may change its access list", Fix{}, ErrOthersWrite))
		owner = "" // so its own entries are judged as any other's
	}
	judge := func(n node) error {
		if n.dacl != nil {
			return othersACL(n, path, owner, false, h)
		}
		return othersMac(n, path, n.owner, false, h)
	}
	// What is not read is taken out first, so that a yes is found beside it.
	known := without(n, func(e ace) bool { return e.typ != aceAllow && e.typ != aceDeny },
		func(e macACE) bool { return e.flags&macKindMask != macPermit && e.flags&macKindMask != macDeny })
	known.macUnread = ""
	for {
		u, ok := errors.AsType[*Unsafe](judge(known))
		if !ok {
			break
		}
		found = append(found, u)
		if u.Fix.Reset { // a null list, which holds no entry
			break
		}
		known = without(known, func(e ace) bool { return e.typ == aceAllow && e.sid == u.Fix.Revoke },
			func(e macACE) bool { return e.flags&macKindMask == macPermit && e.who == u.Fix.Revoke })
	}
	if len(found) > 0 {
		return found, nil
	}
	if untold != nil {
		return nil, fmt.Errorf("whether its owner is a group: %w", untold)
	}
	why := ""
	if u, ok := errors.AsType[*Unsafe](judge(n)); ok {
		why = u.Observed
	} else if n.zfsList {
		why = "its NFSv4 list on ZFS, system.nfs4_acl_xdr, is not read here"
	} else if n.nfsUnshown {
		why = "its NFS mount cannot show the server's access list"
	}
	if why != "" {
		return nil, fmt.Errorf("%s: %w", why, errors.ErrUnsupported)
	}
	return nil, nil
}

// without is n with the entries of its lists that win or mac answers true of taken out, in lists
// of its own.
func without(n node, win func(ace) bool, mac func(macACE) bool) node {
	if n.dacl != nil {
		n.dacl = &dacl{null: n.dacl.null, aces: slices.DeleteFunc(slices.Clone(n.dacl.aces), win)}
	}
	n.mac = slices.DeleteFunc(slices.Clone(n.mac), mac)
	return n
}

// noPath takes the path from each Fix of found, and the whole Fix of a Windows list where f is the
// top of a volume, told by its handle, or where that cannot be told.
func noPath(found []*Unsafe, n node, f *os.File, h host) {
	var top bool
	var err error
	if len(found) > 0 && n.dacl != nil && h.top != nil {
		top, err = h.top(f)
	}
	for _, u := range found {
		if u.Fix == (Fix{}) {
			continue
		}
		switch {
		case err != nil:
			u.Fix = Fix{}
			u.Observed += "; no fix is given, as whether it is the top of a volume cannot be told: " + err.Error()
		case top:
			noTopFix(u)
		}
		u.Fix.Path = ""
	}
}
