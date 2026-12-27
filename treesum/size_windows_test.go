package treesum

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"golang.org/x/sys/windows"
)

// sparse marks f sparse, as NTFS allocates every byte up to a file's length unless it is.
func sparse(t *testing.T, f *os.File) {
	t.Helper()
	var n uint32
	if err := windows.DeviceIoControl(windows.Handle(f.Fd()), windows.FSCTL_SET_SPARSE, nil, 0, nil, 0, &n, nil); err != nil {
		t.Fatalf("FSCTL_SET_SPARSE: %v", err)
	}
}

// What it costs when this fails: on Windows a file whose list denies the caller read, or one another
// process holds open with no sharing, makes the whole measure an error where Linux and macOS count
// it, and a measure of a tree a running program writes in fails on that program's own open files.
func TestOnWindowsAFileThatDeniesReadOrIsHeldWithNoSharingIsCounted(t *testing.T) {
	t.Parallel()
	for _, row := range []struct {
		name string
		hold func(t *testing.T, path string)
	}{
		{"denies read", denyRead},
		{"is held with no sharing", holdUnshared},
	} {
		t.Run(row.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			path := filepath.Join(dir, "file")
			if err := os.WriteFile(path, bytes.Repeat([]byte{1}, 4096), 0o600); err != nil {
				t.Fatal(err)
			}
			row.hold(t, path)
			if f, err := os.Open(path); err == nil {
				t.Fatalf("a read open of a file that %s succeeded, so the row tests nothing (close: %v)", row.name, f.Close())
			}
			u, err := sized(t, dir, 10)
			if err != nil || u.Entries != 1 || u.Apparent != 4096 || u.Bytes <= 0 {
				t.Fatalf("TreeSize of one 4 KiB file that %s = %+v, %v, and want 1 entry, Apparent 4096 and Bytes above 0", row.name, u, err)
			}
		})
	}
}

// denyRead gives the file at path a list of its own, none from its folder, that denies everyone its
// data and grants everything else, so its removal still goes through. The list is made by
// SetEntriesInAcl, so no descriptor is read through the x/sys copy of one.
func denyRead(t *testing.T, path string) {
	t.Helper()
	everyone, err := windows.CreateWellKnownSid(windows.WinWorldSid)
	if err != nil {
		t.Fatal(err)
	}
	var pin runtime.Pinner // the trustee holds the SID by address alone, which keeps no memory
	defer pin.Unpin()
	pin.Pin(everyone)
	to := windows.TRUSTEE{TrusteeForm: windows.TRUSTEE_IS_SID, TrusteeType: windows.TRUSTEE_IS_WELL_KNOWN_GROUP, TrusteeValue: windows.TrusteeValueFromSID(everyone)}
	dacl, err := windows.ACLFromEntries([]windows.EXPLICIT_ACCESS{
		{AccessPermissions: windows.FILE_READ_DATA, AccessMode: windows.DENY_ACCESS, Inheritance: windows.NO_INHERITANCE, Trustee: to},
		{AccessPermissions: windows.STANDARD_RIGHTS_ALL | 0x1ff, AccessMode: windows.GRANT_ACCESS, Inheritance: windows.NO_INHERITANCE, Trustee: to}, // FILE_ALL_ACCESS
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := windows.SetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION, nil, nil, dacl, nil); err != nil {
		t.Fatal(err)
	}
}

// holdUnshared opens the file at path for read with no sharing until the test ends, as another
// process may hold one.
func holdUnshared(t *testing.T, path string) {
	t.Helper()
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		t.Fatal(err)
	}
	h, err := windows.CreateFile(p, windows.GENERIC_READ, 0, nil, windows.OPEN_EXISTING, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := windows.CloseHandle(h); err != nil {
			t.Error(err)
		}
	})
}
