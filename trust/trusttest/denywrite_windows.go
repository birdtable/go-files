package trusttest

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sync"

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

// shutName is a name one DenyWrite shuts: path itself, or one directly in the folder it names, opened
// with options, FILE_OPEN_REPARSE_POINT for one in the folder. id is the file it was read from,
// folder whether path is one, rights what the DenyWrite denies on it, and held the hold it is of,
// nil before it is shut and once it is put back.
type shutName struct {
	path    string
	options uint32
	id      fileID
	folder  bool
	rights  uint32
	held    *hold
}

// hold is the list of one file that DenyWrites shut: old, as read before the first of them, shut, as
// the system reads it back now, and by, the names each shuts it by. So a DenyWrite of a folder and
// one of a name in it, each of which denies a right on that name, come and go in any order, as on
// Unix, where the two change different modes. under is the hold of the same file whose list
// something else, as a Loosen, changed before this one read it.
type hold struct {
	who   *windows.SID
	old   list
	shut  string
	by    []*shutName
	under *hold
}

// holds are the holds of this process by file, the last made of each, changed under its lock alone.
var holds = struct { //nolint:gochecknoglobals // the tests of one process share it, as they share the files
	sync.Mutex
	of map[fileID]*hold
}{of: map[fileID]*hold{}}

// denyWrite denies this account writeRights on path, and DELETE on each name directly in it where
// it is a folder, and is the put that sets the lists they had. Every list is read before any is
// set. A name with the empty list a Deny sets gives no DELETE as it is, and is left to that Deny.
func denyWrite(path string) (put func(end bool) error, err error) {
	holds.Lock()
	defer holds.Unlock()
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
	names, folder, err := namesIn(root)
	if err != nil {
		return nil, err
	}
	all := []*shutName{{path: path, id: *top.id, folder: folder, rights: writeRights}}
	lists := map[fileID]list{*top.id: top}
	for _, p := range names {
		l, err := ownListOf(p)
		if err != nil {
			return nil, err
		}
		if _, twice := lists[*l.id]; twice || l.empty() { // twice: two names of one file have the one list
			continue
		}
		lists[*l.id] = l
		all = append(all, &shutName{path: p, options: windows.FILE_OPEN_REPARSE_POINT, id: *l.id, rights: windows.DELETE})
	}
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return nil, fmt.Errorf("GetTokenInformation: %w", err)
	}
	for _, n := range all {
		if err := n.deny(user.User.Sid, lists[n.id]); err != nil {
			if perr := putNames(all, true); perr != nil {
				return nil, errors.Join(err, fmt.Errorf("putting back the lists it read: %w", perr))
			}
			return nil, fmt.Errorf("%w; the lists it read are put back", err)
		}
	}
	return func(end bool) error {
		holds.Lock()
		defer holds.Unlock()
		return putNames(all, end)
	}, nil
}

// namesIn is the path of each name directly in root, and whether root is a folder: one that is not
// has none.
func namesIn(root string) (names []string, folder bool, err error) {
	info, err := os.Stat(root)
	if err != nil {
		return nil, false, fmt.Errorf("is it a folder: %w", err)
	}
	if !info.IsDir() {
		return nil, false, nil
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil, true, fmt.Errorf("the names in it: %w", err)
	}
	for _, e := range entries {
		names = append(names, filepath.Join(root, e.Name()))
	}
	return names, true, nil
}

// deny denies who n's rights on it. l is the list it has: the one a hold of its file set, which n
// then joins, or one no hold knows, which a new hold keeps to put back.
func (n *shutName) deny(who *windows.SID, l list) error {
	before := l.sd.String()
	h := holds.of[n.id]
	if h == nil || h.shut != before {
		h = &hold{who: who, old: l, shut: before, under: h}
		holds.of[n.id] = h
	}
	h.by = append(h.by, n)
	n.held = h
	err := h.set(n)
	if err == nil {
		return nil
	}
	if now, nerr := listNow(n.path, n.options); nerr == nil && now.sd.String() == before {
		h.drop(n) // nothing was changed, so nothing is to be put back
	}
	return fmt.Errorf("%s: %w", n.path, err)
}

// set gives h's file, by the name n, h's old list with the rights denied that every name of h's by
// denies, or the old list itself where by is empty, and keeps the list the system then reads back.
func (h *hold) set(n *shutName) error {
	var rights uint32
	for _, b := range h.by {
		rights |= b.rights
	}
	if rights == 0 {
		return h.old.set(n.path, n.options)
	}
	l, err := h.old.denying(h.who, rights)
	if err != nil {
		return err
	}
	if err := l.set(n.path, n.options); err != nil {
		return err
	}
	now, err := listNow(n.path, n.options)
	if err != nil {
		return err
	}
	h.shut = now.sd.String()
	return nil
}

// drop takes n out of h, and h out of holds once it has no name, for the hold under it that has one.
func (h *hold) drop(n *shutName) {
	n.held = nil
	h.by = slices.DeleteFunc(h.by, func(b *shutName) bool { return b == n })
	if len(h.by) > 0 || holds.of[n.id] != h {
		return
	}
	delete(holds.of, n.id)
	for u := h.under; u != nil; u = u.under {
		if len(u.by) > 0 {
			holds.of[n.id] = u
			return
		}
	}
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

// put gives back the rights n denies, on the file its list was read from alone: at the test's end,
// end, whatever the list is by then, and before it only where the list is still the one its hold set.
// What another DenyWrite denies on the file stays denied. Once it has put the list back it does
// nothing, so what the test did with the name after a restore stands; where a restore found the old
// list there already, set by something else, the end sets it once more. A file another was put in place of is gone, as a
// removed one is, and has nothing to put back; a folder at path that another was put in place of is
// errSwapped.
func (n *shutName) put(end bool) error {
	h := n.held
	if h == nil {
		return nil
	}
	if end {
		defer h.drop(n)
	}
	now, err := listNow(n.path, n.options)
	switch {
	case err != nil:
		return err
	case *now.id != n.id && n.folder:
		return errSwapped
	case *now.id != n.id:
		return nil
	}
	if s := now.sd.String(); !end && s != h.shut {
		switch {
		case s == h.old.sd.String():
			return nil
		case now.empty():
			return errHeld
		}
		return errSince
	}
	by := h.by
	h.by = slices.DeleteFunc(slices.Clone(by), func(b *shutName) bool { return b == n })
	if err := h.set(n); err != nil {
		h.by = by
		return err
	}
	h.drop(n)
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
	h, err := open(path, windows.READ_CONTROL)
	if err != nil {
		return "", err
	}
	root, err := finalPath(h, path) // as denyWrite names each, so one with a dot at its end is found
	if err := errors.Join(err, closed(h, nil)); err != nil {
		return "", err
	}
	names, _, err := namesIn(root)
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
