package trusttest

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"

	"golang.org/x/sys/windows" //nolint:depguard // arch.ports.24: go-files is the platform library that holds the system calls; DenyWrite reads and sets access lists by them
)

// writesStill is why DenyWrite's skip says this account may still write a path it shut, naming the
// cure: a token with SeRestorePrivilege enabled, which First disables.
const writesStill = "as a token with SeRestorePrivilege enabled does, as a hosted runner's has, unless the test package's TestMain gives testkit.Before(trusttest.First)"

const (
	// The rights x/sys does not name, from winnt.h.
	deleteChild = 0x40     // FILE_DELETE_CHILD: to remove a name in a folder, whatever the name's own list says
	allAccess   = 0x1f01ff // FILE_ALL_ACCESS

	// writeRights are the rights DenyWrite takes from path: to write a file's bytes, which is to make
	// a file in a folder; to add to its end, which is to make a folder in one; and to remove a name in
	// a folder, which a file has no use for.
	writeRights = windows.FILE_WRITE_DATA | windows.FILE_APPEND_DATA | deleteChild
)

// shutName is a name DenyWrite shuts: path itself, or one directly in the folder it names, opened
// with options, FILE_OPEN_REPARSE_POINT for one in the folder. old is the list read before any was
// set, shut the list set in its place as the system reads it back, and back whether old was put back.
type shutName struct {
	path    string
	options uint32
	old     list
	shut    string
	back    bool
}

// denyWrite denies this account writeRights on path, and DELETE on each name directly in it where
// it is a folder, and is the put that sets the lists they had. Every list is read before any is
// set. A name with the empty list a Deny sets gives no DELETE as it is, and is left to that Deny.
func denyWrite(path string) (put func(end bool) error, err error) {
	h, err := open(path, windows.READ_CONTROL|windows.FILE_WRITE_DATA)
	if errors.Is(err, fs.ErrPermission) {
		return nil, fmt.Errorf("%w: %w", errShut, err)
	}
	if err != nil {
		return nil, err
	}
	defer windows.CloseHandle(h) //nolint:errcheck // a handle only read
	top, err := readList(h, path, true)
	if err != nil {
		return nil, err
	}
	root, err := finalPath(h, path)
	if err != nil {
		return nil, err
	}
	names, err := namesIn(root)
	if err != nil {
		return nil, err
	}
	all := []*shutName{{path: path, old: top}}
	for _, p := range names {
		l, err := ownListOf(p)
		if err != nil {
			return nil, err
		}
		if !l.empty() {
			all = append(all, &shutName{path: p, options: windows.FILE_OPEN_REPARSE_POINT, old: l})
		}
	}
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return nil, fmt.Errorf("GetTokenInformation: %w", err)
	}
	rights := uint32(writeRights)
	for _, n := range all {
		if err := n.deny(user.User.Sid, rights); err != nil {
			if perr := putNames(all, true); perr != nil {
				return nil, errors.Join(err, fmt.Errorf("putting back the lists it read: %w", perr))
			}
			return nil, fmt.Errorf("%w; the lists it read are put back", err)
		}
		rights = windows.DELETE // of each name after path
	}
	return func(end bool) error { return putNames(all, end) }, nil
}

// namesIn is the path of each name directly in root, none where root is no folder.
func namesIn(root string) ([]string, error) {
	info, err := os.Stat(root)
	if err != nil {
		return nil, fmt.Errorf("is it a folder: %w", err)
	}
	if !info.IsDir() {
		return nil, nil
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil, fmt.Errorf("the names in it: %w", err)
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		names = append(names, filepath.Join(root, e.Name()))
	}
	return names, nil
}

// deny sets n's list with rights denied to who, and keeps the list the system then reads back.
func (n *shutName) deny(who *windows.SID, rights uint32) error {
	l, err := n.old.denying(who, rights)
	if err != nil {
		return fmt.Errorf("%s: %w", n.path, err)
	}
	if err := l.set(n.path, n.options); err != nil {
		return err
	}
	now, err := listNow(n.path, n.options)
	if err != nil {
		return err
	}
	n.shut = now.sd.String()
	return nil
}

// denying is l with an entry before every other that denies who rights, on the name alone. A null
// list lets everyone do anything, where a list of the one entry would let no one, so it is made a
// list that lets Everyone.
func (l list) denying(who *windows.SID, rights uint32) (list, error) {
	var pin runtime.Pinner
	defer pin.Unpin()
	es := []windows.EXPLICIT_ACCESS{explicit(who, windows.DENY_ACCESS, rights, &pin)}
	if l.dacl == nil {
		all, err := windows.StringToSid(everyone)
		if err != nil {
			return list{}, fmt.Errorf("ConvertStringSidToSid: %w", err)
		}
		es = append(es, explicit(all, windows.GRANT_ACCESS, allAccess, &pin))
	}
	acl, err := windows.ACLFromEntries(es, l.dacl)
	if err != nil {
		return list{}, fmt.Errorf("SetEntriesInAcl: %w", err)
	}
	sd, err := windows.NewSecurityDescriptor()
	if err != nil {
		return list{}, fmt.Errorf("InitializeSecurityDescriptor: %w", err)
	}
	if err := sd.SetDACL(acl, true, false); err != nil {
		return list{}, fmt.Errorf("SetSecurityDescriptorDacl: %w", err)
	}
	// One that holds the list's own bytes, where sd holds only their address, given it by the system.
	whole, err := sd.ToSelfRelative()
	runtime.KeepAlive(acl)
	if err != nil {
		return list{}, fmt.Errorf("MakeSelfRelativeSD: %w", err)
	}
	l.sd = whole
	if l.dacl, _, err = whole.DACL(); err != nil {
		return list{}, fmt.Errorf("GetSecurityDescriptorDacl: %w", err)
	}
	return l, nil
}

// listNow is the list of path now, opened by reopen with options, as its owner reads it under any
// list.
func listNow(path string, options uint32) (list, error) {
	h, err := reopen(path, false, options)
	if err != nil {
		return list{}, err
	}
	defer windows.CloseHandle(h) //nolint:errcheck // a handle only read
	return readList(h, path, true)
}

// errHeld is a name a later Deny holds, whose list is left to it until the test's end.
var errHeld = errors.New("a Deny holds it")

// putNames puts back each of all, path first. Before the test's end, path held by a later Deny
// leaves everything as it is, as no name in it can be reached, and path changed since is errSince;
// a name in it that was changed since is left for the test's end. A name gone has nothing to put
// back, and one that fails stops none after it.
func putNames(all []*shutName, end bool) error {
	var errs []error
	for i, n := range all {
		err := n.put(end)
		switch {
		case i == 0 && errors.Is(err, errHeld):
			return nil
		case i == 0 && errors.Is(err, errSince):
			return err
		case err == nil, errors.Is(err, errHeld), errors.Is(err, errSince), errors.Is(err, fs.ErrNotExist):
		default:
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// put sets n's old list back, on the file it was read from alone: at the test's end, end, whatever
// the list is by then, and before it only where the list is still the one deny set. Once put back,
// it is set again only where it is found shut again, as a later change's own put leaves it, so what
// the test did with the name after a restore stands.
func (n *shutName) put(end bool) error {
	now, err := listNow(n.path, n.options)
	same := err == nil && *now.id == *n.old.id
	shut := same && now.sd.String() == n.shut
	switch {
	case n.back && !shut:
		return nil
	case err != nil:
		return err
	case same && now.sd.String() == n.old.sd.String():
		n.back = true
		return nil
	case !end && same && !shut && now.empty():
		return errHeld
	case !end && same && !shut:
		return errSince
	}
	if err := n.old.set(n.path, n.options); err != nil {
		return err
	}
	n.back = true
	return nil
}

// tryWrite is nil where this account may write path by any of writeRights, or remove a name
// directly in it. It asks by opens alone, each for one right, with backup semantics, by which a
// token with SeRestorePrivilege enabled gets past the lists; it makes no name.
func tryWrite(path string) (made string, err error) {
	for _, right := range []uint32{windows.FILE_WRITE_DATA, windows.FILE_APPEND_DATA, deleteChild} {
		h, err := open(path, right)
		if err := closed(h, err); !errors.Is(err, fs.ErrPermission) {
			return "", err
		}
	}
	names, err := namesIn(path)
	if err != nil {
		return "", err
	}
	for _, p := range names {
		h, err := openOwn(p, windows.DELETE)
		if err := closed(h, err); !errors.Is(err, fs.ErrPermission) {
			return "", err
		}
	}
	return "", fs.ErrPermission
}

// closed is err, the open's that answered h, or where it opened, what closing h says.
func closed(h windows.Handle, err error) error {
	if err != nil {
		return err
	}
	if err := windows.CloseHandle(h); err != nil {
		return fmt.Errorf("CloseHandle: %w", err)
	}
	return nil
}
