package trusttest

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

// The groups Loosen lets in on Windows.
const (
	users    = "S-1-5-32-545"
	everyone = "S-1-1-0"
)

// opensStill is why Deny's skip says this account still opens a name it denied, naming the cure:
// on Windows it is mostly a token with SeBackupPrivilege enabled, as a hosted runner's elevated one
// has, whose read-only open asks for backup semantics, and First, given to testkit.Before in the
// test package's TestMain, disables it.
const opensStill = "as a token with SeBackupPrivilege enabled does, as a hosted runner's has, unless the test package's TestMain gives testkit.Before(trusttest.First), or an account the list lets in"

// identify is SECURITY_SQOS_PRESENT with SECURITY_IDENTIFICATION, internal/winapi's Identify, which
// trusttest may not import: where an open lands on a named pipe, its server may learn who the
// caller is and act as it in nothing.
const identify = windows.SECURITY_SQOS_PRESENT | windows.SECURITY_IDENTIFICATION

// createFile is windows.CreateFile with identify added to flags, trusttest's one CreateFile.
func createFile(name *uint16, access, share, disposition, flags uint32, template windows.Handle) (windows.Handle, error) {
	return windows.CreateFile(name, access, share, nil, disposition, flags|identify, template)
}

// identifyOnly is the SECURITY_QUALITY_OF_SERVICE reopen gives NtCreateFile: identification, with
// static tracking, as internal/winapi's OpenAt gives it.
func identifyOnly() *windows.SECURITY_QUALITY_OF_SERVICE {
	return &windows.SECURITY_QUALITY_OF_SERVICE{
		Length:              uint32(unsafe.Sizeof(windows.SECURITY_QUALITY_OF_SERVICE{})),
		ImpersonationLevel:  windows.SecurityIdentification,
		ContextTrackingMode: windows.SECURITY_STATIC_TRACKING,
	}
}

// entry is the allow entry that lets who in: Users or Everyone, with the rights to read or to
// write a file, as explicit makes it with pin.
func entry(who Who, pin *runtime.Pinner) (windows.EXPLICIT_ACCESS, error) {
	sid, rights := everyone, uint32(windows.FILE_GENERIC_WRITE)
	if who == GroupReads || who == GroupWrites {
		sid = users
	}
	if who == GroupReads || who == OthersRead {
		rights = windows.FILE_GENERIC_READ
	}
	s, err := windows.StringToSid(sid)
	if err != nil {
		return windows.EXPLICIT_ACCESS{}, err
	}
	return explicit(s, windows.GRANT_ACCESS, rights, pin), nil
}

// explicit is the entry that grants who rights, or denies it them, as mode says, on the name alone.
// It holds who by its address alone, which the garbage collector does not follow, so explicit pins
// it with pin: the entry is good until pin is unpinned.
func explicit(who *windows.SID, mode windows.ACCESS_MODE, rights uint32, pin *runtime.Pinner) windows.EXPLICIT_ACCESS {
	pin.Pin(who)
	return windows.EXPLICIT_ACCESS{
		AccessPermissions: windows.ACCESS_MASK(rights),
		AccessMode:        mode,
		Inheritance:       windows.NO_INHERITANCE,
		Trustee: windows.TRUSTEE{
			TrusteeForm:  windows.TRUSTEE_IS_SID,
			TrusteeType:  windows.TRUSTEE_IS_UNKNOWN,
			TrusteeValue: windows.TrusteeValueFromSID(who),
		},
	}
}

// loosen adds who's allow entry to path's access list, and is the put that sets the list it had.
// A null list lets everyone do anything already, and is left as it is.
func loosen(path string, who Who) (func() error, error) {
	return loosenWith(path, who, windows.ACLFromEntries)
}

// loosenWith is loosen, making the new list by list: windows.ACLFromEntries, or in trusttest's own
// tests one that first has the memory nothing holds collected and used again.
func loosenWith(path string, who Who, list func([]windows.EXPLICIT_ACCESS, *windows.ACL) (*windows.ACL, error)) (func() error, error) {
	var pin runtime.Pinner
	defer pin.Unpin()
	e, err := entry(who, &pin)
	if err != nil {
		return nil, err
	}
	old, err := listOf(path)
	if err != nil {
		return nil, err
	}
	if old.dacl == nil {
		return func() error { return nil }, nil
	}
	acl, err := list([]windows.EXPLICIT_ACCESS{e}, old.dacl)
	if err != nil {
		return nil, fmt.Errorf("SetEntriesInAcl: %w", err)
	}
	if err := setList(path, acl, old.protected); err != nil {
		return nil, err
	}
	return old.put(path), nil
}

// deny gives path an empty access list that takes nothing from the folder above, and is the put
// that sets the list it had. SetSecurityInfo passes the empty list on to each name beneath a
// folder, so the list of each is read first, and put back after the folder's. Each list, the
// folder's among them, is put back only on the file it was read from.
func deny(path string) (func() error, error) { return denyWith(path, setList) }

// denyWith is deny, setting the empty list by set: setList, or in trusttest's own tests one that
// fails once it has set it, as SetSecurityInfo may partway through passing it on. Where set
// fails, what was read is put back at once, and the error says both. The names beneath are those
// of the folder the handle the list is read on names, a junction at path followed, as the set
// follows it.
func denyWith(path string, set func(string, *windows.ACL, bool) error) (func() error, error) {
	h, err := open(path, windows.READ_CONTROL)
	if err != nil {
		return nil, err
	}
	defer windows.CloseHandle(h) //nolint:errcheck // a handle only read
	old, err := readList(h, path, true)
	if err != nil {
		return nil, err
	}
	root, err := finalPath(h, path)
	if err != nil {
		return nil, err
	}
	beneath, err := listsBeneath(root)
	if err != nil {
		return nil, err
	}
	// An empty list read from its SDDL: ACLFromEntries(nil, nil) panics in x/sys, which reads the
	// size of the null list SetEntriesInAcl answers for no entries.
	sd, err := securityFromString("D:P")
	if err != nil {
		return nil, fmt.Errorf("an empty list: %w", err)
	}
	acl, _, err := sd.DACL()
	if err != nil {
		return nil, fmt.Errorf("an empty list: %w", err)
	}
	if acl == nil {
		return nil, errors.New("an empty list: D:P read as a null list")
	}
	put := func() error {
		if err := old.set(path, 0); err != nil {
			return err
		}
		return putBeneath(beneath)
	}
	if err := set(path, acl, true); err != nil {
		if perr := put(); perr != nil {
			return nil, errors.Join(err, fmt.Errorf("putting back the lists it read: %w", perr))
		}
		return nil, fmt.Errorf("%w; the lists it read are put back", err)
	}
	return put, nil
}

// finalPath is the name GetFinalPathNameByHandle gives h, opened at path, in its \\?\ form, which
// every open of a name beneath it takes as it is.
func finalPath(h windows.Handle, path string) (string, error) {
	const normalizedDOS = 0x0 // FILE_NAME_NORMALIZED | VOLUME_NAME_DOS, from fileapi.h, which x/sys does not name
	for size := uint32(windows.MAX_PATH); ; {
		buf := make([]uint16, size)
		n, err := windows.GetFinalPathNameByHandle(h, &buf[0], size, normalizedDOS)
		if err != nil {
			return "", &fs.PathError{Op: "GetFinalPathNameByHandle", Path: path, Err: err}
		}
		if n < size {
			return windows.UTF16ToString(buf[:n]), nil
		}
		size = n
	}
}

// named is the access list of a name beneath a folder deny was given, read before the folder's
// was set.
type named struct {
	path string
	list list
}

// listsBeneath is the access list of each name beneath root, a folder's final name, in the order a
// walk meets them: each folder before the names it holds. A link or junction beneath is read as
// itself, and not followed. A file has none beneath it. A folder beneath that it may not list, its
// own list the empty one Deny sets, is a Deny's of its own: nothing passes on beneath it, and that
// Deny puts back what it holds, so its own list alone is read.
func listsBeneath(root string) ([]named, error) {
	var all []named
	err := filepath.WalkDir(root, func(p string, _ fs.DirEntry, err error) error {
		if errors.Is(err, fs.ErrPermission) && len(all) > 0 && all[len(all)-1].path == p && all[len(all)-1].list.empty() {
			return fs.SkipDir
		}
		if err != nil || p == root {
			return err
		}
		l, err := ownListOf(p)
		if err != nil {
			return err
		}
		all = append(all, named{path: p, list: l})
		return nil
	})
	return all, err
}

// putBeneath sets back the list of each name in all, in its order, on the name itself and not
// what a link names, and only where the name still holds the file the list was read from. A name
// gone has nothing to put back, and a put that fails, or a name that holds another file, stops
// none after it.
func putBeneath(all []named) error {
	var errs []error
	for _, n := range all {
		if err := n.list.set(n.path, windows.FILE_OPEN_REPARSE_POINT); err != nil && !errors.Is(err, fs.ErrNotExist) {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// list is a name's access list as it was read: nil for a null or absent one, which lets
// everyone do anything, whether it takes nothing from the folder above, and whether it was marked
// auto-inherited (AI). sd is the descriptor read, which holds dacl's bytes and is what put sets
// back. id, where Deny read the list, is the file it was read from, and set puts it back on that
// file alone.
type list struct {
	sd            *windows.SECURITY_DESCRIPTOR
	dacl          *windows.ACL
	protected     bool
	autoInherited bool
	id            *fileID
}

// empty is whether l is the list Deny sets: no entry, and nothing from the folder above.
func (l list) empty() bool { return l.protected && l.dacl != nil && l.dacl.AceCount == 0 }

// fileID is the file a handle is open on: its volume's serial number and its index on that
// volume, as os.SameFile tells two files apart. Neither read needs an access right on the handle,
// so it is read on reopen's too, which the empty list Deny set opens for no more than to put a
// list back.
type fileID struct {
	volume uint32
	index  uint64
}

// fileInternalInformation is FILE_INFORMATION_CLASS's FileInternalInformation, which x/sys does
// not name: a file's index on its volume, FILE_INTERNAL_INFORMATION, one 64-bit number.
const fileInternalInformation = 6

// errNotRead is a name Deny's put finds holding a file other than the one whose list it read, as
// one removed and made again, or one reached by a link or a junction put on the way to it: the
// list read was never that file's, so it is not given it.
var errNotRead = errors.New("it holds a file other than the one whose access list was read, so that list is not put on it")

// idOf is the file h, opened at path, is open on.
func idOf(h windows.Handle, path string) (fileID, error) {
	var id fileID
	if err := windows.GetVolumeInformationByHandle(h, nil, 0, &id.volume, nil, nil, nil, 0); err != nil {
		return fileID{}, &fs.PathError{Op: "GetVolumeInformationByHandle", Path: path, Err: err}
	}
	if err := windows.NtQueryInformationFile(h, &windows.IO_STATUS_BLOCK{}, (*byte)(unsafe.Pointer(&id.index)), uint32(unsafe.Sizeof(id.index)), fileInternalInformation); err != nil { //nolint:gosec // G103: FILE_INTERNAL_INFORMATION is filled by address, and x/sys has no type for it
		return fileID{}, &fs.PathError{Op: "NtQueryInformationFile", Path: path, Err: err}
	}
	return id, nil
}

// put is the put that sets l back on path as it was read, by SetKernelObjectSecurity, which
// writes the list and its control bits as given, the auto-inherited mark (AI) where set asks it:
// SetSecurityInfo marks an inheriting list auto-inherited, which the list found need not have
// been, so the list after would not be the one found. SetKernelObjectSecurity passes the list on
// to no name beneath a folder.
func (l list) put(path string) func() error {
	return func() error { return l.set(path, 0) }
}

// set sets l back on path, opened by reopen with options; where l has its id, only if the handle
// is open on that file, and a name that holds another is refused, its list left as it is.
func (l list) set(path string, options uint32) error {
	h, err := reopen(path, true, options)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(h) //nolint:errcheck // the change is made or refused by SetKernelObjectSecurity
	if l.id != nil {
		id, err := idOf(h, path)
		if err != nil {
			return err
		}
		if id != *l.id {
			return &fs.PathError{Op: "put back", Path: path, Err: errNotRead}
		}
	}
	info := windows.SECURITY_INFORMATION(windows.DACL_SECURITY_INFORMATION | windows.UNPROTECTED_DACL_SECURITY_INFORMATION)
	if l.protected {
		info = windows.DACL_SECURITY_INFORMATION | windows.PROTECTED_DACL_SECURITY_INFORMATION
	}
	if err := windows.SetKernelObjectSecurity(h, info, l.sd); err != nil {
		return &fs.PathError{Op: "SetKernelObjectSecurity", Path: path, Err: err}
	}
	if !l.autoInherited {
		return nil
	}
	return l.setAutoInherited(h, path, info)
}

// setAutoInherited sets l on h, open at path, a second time, its descriptor asking
// auto-inheritance (SE_DACL_AUTO_INHERIT_REQ), without which the system drops the auto-inherited
// mark from the list it writes. Asked it, the system may take the entries a list inherits from
// the list the file has, not the one given, so set has given it l already, and the entries are
// l's either way. The request is taken off l's descriptor after, which is as it was read.
func (l list) setAutoInherited(h windows.Handle, path string, info windows.SECURITY_INFORMATION) error {
	if err := l.sd.SetControl(windows.SE_DACL_AUTO_INHERIT_REQ, windows.SE_DACL_AUTO_INHERIT_REQ); err != nil {
		return &fs.PathError{Op: "SetSecurityDescriptorControl", Path: path, Err: err}
	}
	err := windows.SetKernelObjectSecurity(h, info, l.sd)
	if err != nil {
		err = &fs.PathError{Op: "SetKernelObjectSecurity", Path: path, Err: err}
	}
	if cerr := l.sd.SetControl(windows.SE_DACL_AUTO_INHERIT_REQ, 0); cerr != nil {
		err = errors.Join(err, &fs.PathError{Op: "SetSecurityDescriptorControl", Path: path, Err: cerr})
	}
	return err
}

// reopen opens path, following a link unless options holds FILE_OPEN_REPARSE_POINT, asking
// READ_CONTROL alone to read its list, and WRITE_DAC with it where write, to put the list back:
// the two rights its owner keeps under any list, each call asking its rights on its own line.
// CreateFile adds SYNCHRONIZE and FILE_READ_ATTRIBUTES to what it is asked, which Deny's empty
// list refuses the owner too, so path is opened by NtCreateFile beneath its folder, asking no
// synchronous I/O, which would need SYNCHRONIZE. The folder is opened to traverse it, so a name
// beneath a folder Deny was given is reopened once the folder's list is back. A path in the \\?\ form,
// as finalPath gives, is whole, and is cleaned alone, of a backslash at its end: filepath.Abs asks
// GetFullPathName, which takes a dot or a space off a name's end too, and so gives another name.
func reopen(path string, write bool, options uint32) (windows.Handle, error) {
	abs := filepath.Clean(path)
	if !strings.HasPrefix(path, `\\?\`) {
		var err error
		if abs, err = filepath.Abs(path); err != nil {
			return 0, &fs.PathError{Op: "open", Path: path, Err: err}
		}
	}
	d, err := windows.UTF16PtrFromString(filepath.Dir(abs))
	if err != nil {
		return 0, &fs.PathError{Op: "open", Path: path, Err: err}
	}
	dir, err := createFile(d, windows.FILE_TRAVERSE, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS, 0)
	if err != nil {
		return 0, &fs.PathError{Op: "open", Path: filepath.Dir(abs), Err: err}
	}
	defer windows.CloseHandle(dir) //nolint:errcheck // a folder only opened beneath
	name, err := windows.NewNTUnicodeString(filepath.Base(abs))
	if err != nil {
		return 0, &fs.PathError{Op: "open", Path: path, Err: err}
	}
	attrs := windows.OBJECT_ATTRIBUTES{Length: uint32(unsafe.Sizeof(windows.OBJECT_ATTRIBUTES{})), RootDirectory: dir, ObjectName: name, Attributes: windows.OBJ_CASE_INSENSITIVE, SecurityQoS: identifyOnly()}
	const share = windows.FILE_SHARE_READ | windows.FILE_SHARE_WRITE | windows.FILE_SHARE_DELETE
	var h windows.Handle
	if !write {
		if err := windows.NtCreateFile(&h, windows.READ_CONTROL, &attrs, &windows.IO_STATUS_BLOCK{}, nil, 0, share, windows.FILE_OPEN, windows.FILE_OPEN_FOR_BACKUP_INTENT|options, 0, 0); err != nil {
			return 0, ntError(path, err)
		}
		return h, nil
	}
	if err := windows.NtCreateFile(&h, windows.READ_CONTROL|windows.WRITE_DAC, &attrs, &windows.IO_STATUS_BLOCK{}, nil, 0,
		share, windows.FILE_OPEN, windows.FILE_OPEN_FOR_BACKUP_INTENT|options, 0, 0); err != nil {
		return 0, ntError(path, err)
	}
	return h, nil
}

// ntError is NtCreateFile's err at path, its status as the Windows error it stands for.
func ntError(path string, err error) error {
	if st := windows.NTStatus(0); errors.As(err, &st) {
		err = st.Errno()
	}
	return &fs.PathError{Op: "NtCreateFile", Path: path, Err: err}
}

// listOf is the access list of path, as Loosen reads it: with no file id, its put the list alone.
func listOf(path string) (list, error) {
	h, err := open(path, windows.READ_CONTROL)
	if err != nil {
		return list{}, err
	}
	defer windows.CloseHandle(h) //nolint:errcheck // a handle only read
	return readList(h, path, false)
}

// ownListOf is the access list of the name path, a link's own for a link. Where its open is
// refused, the name is read by heldListOf.
func ownListOf(path string) (list, error) {
	h, err := openOwn(path, windows.READ_CONTROL)
	if errors.Is(err, windows.ERROR_ACCESS_DENIED) {
		return heldListOf(path, err)
	}
	if err != nil {
		return list{}, err
	}
	defer windows.CloseHandle(h) //nolint:errcheck // a handle only read
	return readList(h, path, true)
}

// openOwn opens the name path with access, a link itself for a link.
func openOwn(path string, access uint32) (windows.Handle, error) {
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return 0, &fs.PathError{Op: "open", Path: path, Err: err}
	}
	h, err := createFile(p, access, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS|windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		return 0, &fs.PathError{Op: "open", Path: path, Err: err}
	}
	return h, nil
}

// heldListOf is the access list of the name path, whose open was refused with denied, read on a
// handle reopen opens with READ_CONTROL alone, the right its owner keeps under any list. It is
// the empty, protected list a Deny of its own holds, which needs no folder above to be read as it
// is; it is put back as read, and that Deny's own put, after, gives the name its list. Any other
// list is not read so, and the name fails with denied.
func heldListOf(path string, denied error) (list, error) {
	h, err := reopen(path, false, windows.FILE_OPEN_REPARSE_POINT)
	if err != nil {
		return list{}, err
	}
	defer windows.CloseHandle(h) //nolint:errcheck // a handle only read
	l, err := readList(h, path, true)
	if err != nil {
		return list{}, err
	}
	if !l.empty() {
		return list{}, denied
	}
	return l, nil
}

// readList is the access list of h, opened at path with READ_CONTROL; where file, with the file h
// is open on, its put's to find.
func readList(h windows.Handle, path string, file bool) (list, error) {
	sd, err := securityInfo(h, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		return list{}, &fs.PathError{Op: "GetSecurityInfo", Path: path, Err: err}
	}
	control, _, err := sd.Control()
	if err != nil {
		return list{}, &fs.PathError{Op: "GetSecurityDescriptorControl", Path: path, Err: err}
	}
	dacl, _, err := sd.DACL()
	if err != nil && !errors.Is(err, windows.ERROR_OBJECT_NOT_FOUND) {
		return list{}, &fs.PathError{Op: "GetSecurityDescriptorDacl", Path: path, Err: err}
	}
	l := list{sd: sd, dacl: dacl, protected: control&windows.SE_DACL_PROTECTED != 0, autoInherited: control&windows.SE_DACL_AUTO_INHERITED != 0}
	if file {
		id, err := idOf(h, path)
		if err != nil {
			return list{}, err
		}
		l.id = &id
	}
	return l, nil
}

// setList sets acl as path's access list, nil a null one, taking nothing from the folder above
// where protected.
func setList(path string, acl *windows.ACL, protected bool) error {
	h, err := open(path, windows.READ_CONTROL|windows.WRITE_DAC)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(h) //nolint:errcheck // the change is made or refused by SetSecurityInfo
	info := windows.SECURITY_INFORMATION(windows.DACL_SECURITY_INFORMATION | windows.UNPROTECTED_DACL_SECURITY_INFORMATION)
	if protected {
		info = windows.DACL_SECURITY_INFORMATION | windows.PROTECTED_DACL_SECURITY_INFORMATION
	}
	if err := windows.SetSecurityInfo(h, windows.SE_FILE_OBJECT, info, nil, nil, acl, nil); err != nil {
		return &fs.PathError{Op: "SetSecurityInfo", Path: path, Err: err}
	}
	return nil
}

// open opens the file or folder path names, following a link, with access, and refuses a name
// on a volume that keeps no access lists.
func open(path string, access uint32) (windows.Handle, error) {
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return 0, &fs.PathError{Op: "open", Path: path, Err: err}
	}
	h, err := createFile(p, access, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS, 0)
	if err != nil {
		return 0, &fs.PathError{Op: "open", Path: path, Err: err}
	}
	var flags uint32
	err = windows.GetVolumeInformationByHandle(h, nil, 0, nil, nil, &flags, nil, 0)
	switch {
	case err != nil:
		err = &fs.PathError{Op: "GetVolumeInformationByHandle", Path: path, Err: err}
	case flags&windows.FILE_PERSISTENT_ACLS == 0:
		err = errNoLists
	}
	if err != nil {
		return 0, errors.Join(err, windows.CloseHandle(h))
	}
	return h, nil
}

// kept is the mode os.Chmod leaves a name given want on Windows, which keeps want's owner write
// bit alone, as the read-only attribute: 0o666 with it, 0o444 without, a folder adding 0o111.
func kept(want fs.FileMode, folder bool) fs.FileMode {
	m := fs.FileMode(0o444)
	if want&0o200 != 0 {
		m = 0o666
	}
	if folder {
		m |= 0o111
	}
	return m
}

// samePath is whether real, path with its links resolved, names path: alike but for case, which
// Windows does not tell apart and EvalSymlinks gives as the folder holds it.
func samePath(real, path string) bool { return strings.EqualFold(real, path) }

// openWrite opens path to write, and closes it at once, writing nothing.
func openWrite(path string) error {
	f, err := os.OpenFile(path, os.O_WRONLY, 0) //nolint:gosec // G304: a candidate of SystemFile's, never written
	if err != nil {
		return err
	}
	return f.Close()
}

// openRead opens path to read: on Windows an open never waits for a pipe's other end.
func openRead(path string) (*os.File, error) {
	return os.Open(path) //nolint:gosec // G304: the path the caller names
}
