package confine

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

// usersSID is BUILTIN\Users, which every account of the machine is in.
const usersSID = "S-1-5-32-545"

// listAt is the owner of path, whether its access list is protected from the folder above, and the
// list's entries, read back from the system by name.
//
//nolint:gosec // G103: an entry's SID starts at SidStart, as the system lays it out
func listAt(t *testing.T, path string) (owner string, protected bool, entries []entry) {
	t.Helper()
	sd, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.OWNER_SECURITY_INFORMATION|windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		t.Fatalf("read the access list of %s: %v", path, err)
	}
	o, _, err := sd.Owner()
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
	for i := range uint32(dacl.AceCount) {
		var ace *windows.ACCESS_ALLOWED_ACE
		if err := windows.GetAce(dacl, i, &ace); err != nil {
			t.Fatal(err)
		}
		entries = append(entries, entry{ace.Header.AceType, ace.Header.AceFlags, ace.Mask, (*windows.SID)(unsafe.Pointer(&ace.SidStart)).String()})
	}
	return o.String(), control&windows.SE_DACL_PROTECTED != 0, entries
}

// readableToUsers gives the folder at path a protected list granting SYSTEM and this account every
// right, and BUILTIN\Users read, each to all the folder holds, as a service's shared folder is.
func readableToUsers(t *testing.T, path string) {
	t.Helper()
	u, err := windows.GetCurrentThreadEffectiveToken().GetTokenUser()
	if err != nil {
		t.Fatal(err)
	}
	sddl := "D:P(A;OICI;FA;;;SY)(A;OICI;FA;;;" + u.User.Sid.String() + ")(A;OICI;FR;;;BU)"
	sd, err := windows.SecurityDescriptorFromString(sddl)
	if err != nil {
		t.Fatal(err)
	}
	dacl, _, err := sd.DACL()
	if err != nil {
		t.Fatal(err)
	}
	if err := windows.SetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION, nil, nil, dacl, nil); err != nil {
		t.Fatal(err)
	}
}

// Each folder MkdirShared makes has no list of its own: its list is unprotected and holds the
// inheritable entries of the folder above alone, BUILTIN\Users' read among them. A folder Mkdir or
// MkdirPrivate makes in the same folder is still the owner-only list.
//
// What it costs when this fails: a service's shared folder is made owner-only, and the accounts it
// is for cannot read it, or Mkdir, asked for a private folder, takes the folder above's grants.
func TestMkdirSharedFolderInheritsTheFolderAbove(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	pub := filepath.Join(dir, "pub")
	if err := os.Mkdir(pub, 0o700); err != nil {
		t.Fatal(err)
	}
	readableToUsers(t, pub)
	root := rootAt(t, dir)
	r, err := MkdirShared(root, filepath.Join("pub", "a", "b"))
	if err != nil {
		t.Fatal(err)
	}
	r.Close()
	u, err := windows.GetCurrentThreadEffectiveToken().GetTokenUser()
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range []string{filepath.Join(pub, "a"), filepath.Join(pub, "a", "b")} {
		owner, protected, got := listAt(t, d)
		if owner != u.User.Sid.String() && owner != "S-1-5-32-544" {
			t.Errorf("%s is %s's, and want this account's or Administrators'", d, owner)
		}
		if protected || !slices.ContainsFunc(got, func(e entry) bool { return e.who == usersSID }) ||
			slices.ContainsFunc(got, func(e entry) bool { return e.flags&windows.INHERITED_ACE == 0 }) {
			t.Errorf("%s: protected %v, list %+v; want unprotected, every entry inherited, BUILTIN\\Users' among them", d, protected, got)
		}
	}
	for what, mk := range map[string]func(*os.Root, string) (*os.Root, error){
		"Mkdir":        func(r *os.Root, n string) (*os.Root, error) { return Mkdir(r, n, 0o755) },
		"MkdirPrivate": MkdirPrivate,
	} {
		r, err := mk(root, filepath.Join("pub", what))
		if err != nil {
			t.Fatalf("%s: %v", what, err)
		}
		r.Close()
		ownerOnlyFolder(t, filepath.Join(pub, what))
	}
}

// MkdirShared refuses with ErrNoAccessList a volume that keeps no access lists, and makes nothing;
// a folder it made that is another account's when opened is refused with ErrOutside and left; a
// junction at a component is refused with ErrOutside, and nothing is made through it.
//
// What it costs when this fails: a shared folder on FAT is taken as made with no owner to hold it
// to, or a folder another account swapped in is answered as this one's, or one made through a
// junction lands in another account's tree.
func TestMkdirSharedRefusesListlessAnotherOwnerAndAJunction(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "target"), 0o700); err != nil {
		t.Fatal(err)
	}
	plantJunction(t, filepath.Join(dir, "target"), filepath.Join(dir, "junction"))
	root := rootAt(t, dir)
	none := func(string) {}
	r, err := mkdirAs(root, "listless", 0o755, inherits, none, true)
	if err == nil {
		r.Close()
	}
	if !errors.Is(err, ErrNoAccessList) {
		t.Errorf("MkdirShared on a volume with no access lists: %v, and want ErrNoAccessList", err)
	}
	if _, err := os.Lstat(filepath.Join(dir, "listless")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("MkdirShared refused on a volume with no access lists made the folder (%v)", err)
	}
	r, err = mkdirAs(root, "elsewhere", 0o755, inheritsElsewhere, none, false)
	if err == nil {
		r.Close()
	}
	if !errors.Is(err, ErrOutside) {
		t.Errorf("a folder MkdirShared made, another account's when opened: %v, and want ErrOutside", err)
	}
	if fi, err := os.Lstat(filepath.Join(dir, "elsewhere")); err != nil || !fi.IsDir() {
		t.Errorf("the folder of another account is %v (%v), and want it left", fi, err)
	}
	r, err = MkdirShared(root, filepath.Join("junction", "new"))
	if err == nil {
		r.Close()
	}
	if !errors.Is(err, ErrOutside) {
		t.Errorf("MkdirShared through a junction: %v, and want ErrOutside", err)
	}
	if names := namesIn(filepath.Join(dir, "target")); len(names) != 0 {
		t.Errorf("the junction's target holds %q, and want nothing made in it", names)
	}
}

// A folder MkdirShared made that carries a list of its own before it is judged is refused with
// ErrOutside, read from the make's own handle, and the folder is left at the name with its list:
// one with an explicit entry granting BUILTIN\Users every right beside what it inherits, and one
// whose list is protected from the folder above. The made folder is held at its name while it is
// judged, so it takes the list where it is; were it not held, an empty folder of this account
// carrying the list is swapped in for it, and refused the same way.
//
// What it costs when this fails: an account that may rename in the folder above swaps in an
// empty folder of this account's that grants it, or that keeps out the folder above's grants, and
// MkdirShared answers it as the made one, so who reaches what the caller makes in it is not the
// folder above's say (confine/mkdir.go).
func TestMkdirSharedRefusesAFolderSwappedInWithAListOfItsOwn(t *testing.T) {
	t.Parallel()
	for what, list := range map[string]func(t *testing.T, path string){
		"an explicit entry for BUILTIN\\Users": func(t *testing.T, path string) {
			t.Helper()
			sd, err := windows.SecurityDescriptorFromString("D:(A;OICI;FA;;;" + usersSID + ")")
			if err != nil {
				t.Fatal(err)
			}
			dacl, _, err := sd.DACL()
			if err != nil {
				t.Fatal(err)
			}
			if err := windows.SetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION|windows.UNPROTECTED_DACL_SECURITY_INFORMATION, nil, nil, dacl, nil); err != nil {
				t.Fatalf("give the folder swapped in an entry of its own: %v", err)
			}
		},
		"a protected list": readableToUsers,
	} {
		dir := t.TempDir()
		made := filepath.Join(dir, "new")
		done := false
		r, err := mkdirAs(rootAt(t, dir), "new", 0o755, inherits, func(step string) {
			if step != stepMadeFolder || done {
				return
			}
			done = true
			if os.Remove(made) == nil { // held, the made folder takes the list where it is
				if err := os.Mkdir(made, 0o700); err != nil {
					t.Fatal(err)
				}
			}
			list(t, made)
		}, false)
		if err == nil {
			r.Close()
		}
		if !done || !errors.Is(err, ErrOutside) {
			t.Errorf("a folder with %s swapped in for one MkdirShared made (reached %v): %v, and want ErrOutside", what, done, err)
		}
		_, protected, got := listAt(t, made)
		if !protected && !slices.ContainsFunc(got, func(e entry) bool { return e.flags&windows.INHERITED_ACE == 0 }) {
			t.Errorf("the folder with %s swapped in has the list %+v, protected %v, and want it left with its own", what, got, protected)
		}
	}
}

// A folder MkdirShared made is never answered as a decoy: an empty folder of this account, made
// under a folder that hands BUILTIN\Users every right by inheritance, renamed in at the name while
// the made folder is judged. The decoy's list is unprotected and every entry of it inherited, as
// the made folder's is, so no read of owner and list tells the two apart. The make's own handle,
// held while the folder is judged, shares no delete, so the made folder cannot be removed from its
// name, and the folder answered is the one made. Nor can the decoy be renamed over it by POSIX
// semantics, which need no remove first (winapi.RenamePOSIX): that rename replaces only a name
// whose every open handle shares delete, and the make's does not. With a handle kept on the decoy,
// as an account that swaps it in keeps one, its list is rewritten once MkdirShared has answered,
// and the folder answered does not take that list.
//
// What it costs when this fails: an account that may rename in the folder above swaps in a folder
// of this account whose list another folder's grants made, MkdirShared answers it, and who reaches
// what the caller makes in it is that other folder's say, or the swapping account's, by the handle
// it kept.
func TestMkdirSharedNeverAnswersAnInheritedDecoyRenamedIn(t *testing.T) {
	t.Parallel()
	u, err := windows.GetCurrentThreadEffectiveToken().GetTokenUser()
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range []struct {
		what        string
		kept, posix bool
	}{
		{"an inherited decoy", false, false},
		{"an inherited decoy with a handle kept on it", true, false},
		{"an inherited decoy renamed over the name by POSIX semantics", false, true},
	} {
		what, kept := row.what, row.kept
		dir := t.TempDir()
		elsewhere := filepath.Join(dir, "elsewhere")
		if err := os.Mkdir(elsewhere, 0o700); err != nil {
			t.Fatal(err)
		}
		setList(t, elsewhere, "D:P(A;OICI;FA;;;SY)(A;OICI;FA;;;"+u.User.Sid.String()+")(A;OICI;FA;;;"+usersSID+")",
			windows.PROTECTED_DACL_SECURITY_INFORMATION)
		decoy := filepath.Join(elsewhere, "decoy")
		if err := os.Mkdir(decoy, 0o700); err != nil {
			t.Fatal(err)
		}
		look := lookByHandle(t, decoy)
		made := filepath.Join(dir, "new")
		var h windows.Handle
		var madeLook os.FileInfo
		var removed error
		done := false
		r, err := mkdirAs(rootAt(t, dir), "new", 0o755, inherits, func(step string) {
			if step != stepMadeFolder || done {
				return
			}
			done = true
			madeLook = lookByHandle(t, made)
			if kept {
				h = keptOn(t, decoy)
			}
			if row.posix {
				removed = renameOver(t, decoy, dir, "new")
				return
			}
			if removed = os.Remove(made); removed != nil {
				return
			}
			if err := os.Rename(decoy, made); err != nil {
				t.Fatalf("rename the decoy in at the name: %v", err)
			}
		}, false)
		if !done {
			t.Fatalf("%s: MkdirShared never reached the step after a folder is made", what)
		}
		if !heldAtName(removed) {
			t.Errorf("%s: the folder MkdirShared made, removed or replaced while it was judged: %v, and want a sharing violation: it is held at its name", what, removed)
		}
		if kept {
			listByHandle(t, h, "D:(A;OICI;FA;;;"+usersSID+")")
		}
		if err != nil {
			t.Fatalf("%s: MkdirShared: %v, and want the folder it made answered", what, err)
		}
		f, err := r.Open(".")
		if err != nil {
			t.Fatal(errors.Join(err, r.Close()))
		}
		got, err := f.Stat()
		if err := errors.Join(err, f.Close(), r.Close()); err != nil {
			t.Fatal(err)
		}
		if os.SameFile(got, look) {
			t.Errorf("%s: MkdirShared answered the decoy renamed in at the name, and want the folder it made", what)
		}
		if !os.SameFile(got, madeLook) {
			t.Errorf("%s: MkdirShared answered a folder that is not the one it made", what)
		}
		if _, _, entries := listAt(t, made); slices.ContainsFunc(entries, func(e entry) bool { return e.flags&windows.INHERITED_ACE == 0 }) {
			t.Errorf("%s: the folder at the name has the list %+v, an entry of its own among them, and want every entry inherited", what, entries)
		}
	}
}

// setList gives the folder at path the access list sddl, by name, with how, protected or not.
func setList(t *testing.T, path, sddl string, how windows.SECURITY_INFORMATION) {
	t.Helper()
	sd, err := windows.SecurityDescriptorFromString(sddl)
	if err != nil {
		t.Fatal(err)
	}
	dacl, _, err := sd.DACL()
	if err != nil {
		t.Fatal(err)
	}
	if err := windows.SetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION|how, nil, nil, dacl, nil); err != nil {
		t.Fatalf("list %s as %s: %v", path, sddl, err)
	}
}

// keptOn opens the folder at path to rewrite its list, sharing all, so it can still be renamed,
// and holds the handle until the test ends, as an account that swaps the folder in keeps one.
func keptOn(t *testing.T, path string) windows.Handle {
	t.Helper()
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		t.Fatal(err)
	}
	h, err := windows.CreateFile(p, windows.READ_CONTROL|windows.WRITE_DAC, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		nil, windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS, 0)
	if err != nil {
		t.Fatalf("keep a handle on %s: %v", path, err)
	}
	t.Cleanup(func() { _ = windows.CloseHandle(h) })
	return h
}

// listByHandle gives the folder open at h the unprotected access list sddl, an entry of its own.
func listByHandle(t *testing.T, h windows.Handle, sddl string) {
	t.Helper()
	sd, err := windows.SecurityDescriptorFromString(sddl)
	if err != nil {
		t.Fatal(err)
	}
	dacl, _, err := sd.DACL()
	if err != nil {
		t.Fatal(err)
	}
	if err := windows.SetSecurityInfo(h, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION|windows.UNPROTECTED_DACL_SECURITY_INFORMATION, nil, nil, dacl, nil); err != nil {
		t.Fatalf("rewrite the list by the kept handle: %v", err)
	}
}

// makeHolds is true: each make, Mkdir's, MkdirShared's, MkdirFresh's and CopyTree's, holds its own
// handle, which shares no delete, while it judges the folder made, so the folder cannot be removed
// from its name until it is answered.
const makeHolds = true

// heldAtName says that err, a remove of a folder a make made, was refused as a sharing
// violation: the make's own handle, which shares no delete, holds the folder at its name.
func heldAtName(err error) bool { return errors.Is(err, windows.ERROR_SHARING_VIOLATION) }

// renameOver renames the folder at from over name in the folder at dir by POSIX semantics, with no
// remove first, as winapi.RenamePOSIX does (FileRenameInformationEx, 65, with
// FILE_RENAME_REPLACE_IF_EXISTS and FILE_RENAME_POSIX_SEMANTICS), and answers the rename's error as
// a Win32 one.
func renameOver(t *testing.T, from, dir, name string) error {
	t.Helper()
	p, err := windows.UTF16PtrFromString(from)
	if err != nil {
		t.Fatal(err)
	}
	h, err := windows.CreateFile(p, windows.DELETE|windows.SYNCHRONIZE, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		nil, windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS, 0)
	if err != nil {
		t.Fatalf("open %s to rename it: %v", from, err)
	}
	defer func() { _ = windows.CloseHandle(h) }()
	d, err := os.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	n, err := windows.UTF16FromString(name)
	if err != nil {
		t.Fatal(err)
	}
	info := struct {
		flags          uint32
		rootDirectory  windows.Handle
		fileNameLength uint32
		fileName       [windows.MAX_PATH]uint16
	}{flags: windows.FILE_RENAME_REPLACE_IF_EXISTS | windows.FILE_RENAME_POSIX_SEMANTICS, rootDirectory: windows.Handle(d.Fd()), fileNameLength: uint32(2 * (len(n) - 1))}
	copy(info.fileName[:], n)
	err = windows.NtSetInformationFile(h, &windows.IO_STATUS_BLOCK{}, (*byte)(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info)), 65) //nolint:gosec // G103: the pointer is to info, a FILE_RENAME_INFORMATION_EX, for the one call
	if st, ok := errors.AsType[windows.NTStatus](err); ok {
		return st.Errno()
	}
	return err
}

// lookByHandle is the look of the folder at path read through a handle opened on it, which carries
// the folder's file ID at once, so os.SameFile compares that folder wherever its name goes after.
func lookByHandle(t *testing.T, path string) os.FileInfo {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	look, err := f.Stat()
	if err := errors.Join(err, f.Close()); err != nil {
		t.Fatal(err)
	}
	return look
}
