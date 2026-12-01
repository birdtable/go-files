package trust

import (
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

// shortReads is how many times a row reads each short descriptor: the system's allocation ends at
// a page's edge only now and then, and a read past it faults only there.
const shortReads = 2000

// shortFolder is a folder of the test's, owned by Administrators, with a null access list that
// takes nothing from the folder above, open at h with READ_CONTROL: its descriptor is 20 bytes with
// the list alone and 36 with the owner, under SECURITY_DESCRIPTOR's 40, which x/sys' copy reads.
// Administrators may own it where the token is elevated, as on CI's runners.
func shortFolder(t *testing.T) (path string, h windows.Handle) {
	t.Helper()
	path = t.TempDir()
	admins, err := windows.CreateWellKnownSid(windows.WinBuiltinAdministratorsSid)
	if err != nil {
		t.Fatal(err)
	}
	info := windows.SECURITY_INFORMATION(windows.OWNER_SECURITY_INFORMATION | windows.DACL_SECURITY_INFORMATION | windows.PROTECTED_DACL_SECURITY_INFORMATION)
	if err := windows.SetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, info, admins, nil, nil, nil); err != nil {
		t.Fatalf("give %s Administrators as its owner and a null list (the token must be elevated): %v", path, err)
	}
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		t.Fatal(err)
	}
	h, err = windows.CreateFile(p, windows.READ_CONTROL, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		nil, windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = windows.CloseHandle(h) })
	return path, h
}

// isShort fails t unless sd was read with no error, is shorter than SECURITY_DESCRIPTOR, so the
// read is of the descriptor x/sys' copy reads past, and its copy is zero past its length, as a
// copy that read no further than the descriptor is.
func isShort(t *testing.T, sd *windows.SECURITY_DESCRIPTOR, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
	n := int(sd.Length())
	if n >= 40 {
		t.Fatalf("the descriptor is %d bytes, and want one under SECURITY_DESCRIPTOR's 40", n)
	}
	// The copy is at least 40 bytes, and zero past n: a byte there that is not zero was read past
	// the system's descriptor.
	for i, b := range unsafe.Slice((*byte)(unsafe.Pointer(sd)), 40)[n:] { //nolint:gosec // G103: the copy the read answered is at least SECURITY_DESCRIPTOR's 40 bytes
		if b != 0 {
			t.Fatalf("byte %d of a %d-byte descriptor's copy is %#x, read past the system's descriptor, and want 0", n+i, n, b)
		}
	}
}

// TestTrustReadsAShortDescriptorAtItsOwnLength reads, shortReads times, a folder's facts, its
// owner Administrators and its access list null, each read of its descriptor under
// SECURITY_DESCRIPTOR's 40 bytes, and wants each read whole, with no fault, and the owner and the
// null list read back; and its reads through winapi's, by handle, by name and from
// SDDL, at the same lengths.
//
// What it costs when this fails: Check, judging a path whose list is null or whose owner is a
// short well-known SID, reads past the system's allocation, and on windows/arm64, where that
// allocation ends at a page's edge, the program faults where it should answer that the path is
// not to be trusted.
func TestTrustReadsAShortDescriptorAtItsOwnLength(t *testing.T) {
	t.Parallel()
	path, h := shortFolder(t)
	both := windows.SECURITY_INFORMATION(windows.OWNER_SECURITY_INFORMATION | windows.DACL_SECURITY_INFORMATION)
	t.Run("facts", func(t *testing.T) {
		t.Parallel()
		for range shortReads {
			n, err := facts(h, path)
			if err != nil {
				t.Fatal(err)
			}
			if n.owner != "S-1-5-32-544" || n.dacl == nil || !n.dacl.null {
				t.Fatalf("facts of a folder owned by Administrators with a null list: the owner %s, the list %+v", n.owner, n.dacl)
			}
		}
	})
	for _, r := range []struct {
		name string
		read func() (*windows.SECURITY_DESCRIPTOR, error)
	}{
		{"securityInfo", func() (*windows.SECURITY_DESCRIPTOR, error) { return securityInfo(h, both) }},
		{"namedSecurityInfo", func() (*windows.SECURITY_DESCRIPTOR, error) { return namedSecurityInfo(path, both) }},
		{"securityFromString of a null list", func() (*windows.SECURITY_DESCRIPTOR, error) {
			return securityFromString("D:NO_ACCESS_CONTROL")
		}},
		{"securityFromString of Administrators' owner", func() (*windows.SECURITY_DESCRIPTOR, error) {
			return securityFromString("O:BA")
		}},
	} {
		t.Run(r.name, func(t *testing.T) {
			t.Parallel()
			for range shortReads {
				sd, err := r.read()
				isShort(t, sd, err)
			}
		})
	}
}
