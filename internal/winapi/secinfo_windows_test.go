package winapi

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

// TestEachDescriptorReadReadsAShortDescriptorAtItsOwnLength reads, shortReads times at each of
// winapi's reads, a descriptor of a null access list and one of Administrators' owner, each under
// SECURITY_DESCRIPTOR's 40 bytes, and wants each read whole, with no fault, and each call's answer
// for such a folder: none of it is this account's, narrow, private or inherited.
//
// What it costs when this fails: write, confine, lock or appdirs, opening a folder whose list is
// null or whose owner is a short well-known SID, reads past the system's allocation, and on
// windows/arm64, where that allocation ends at a page's edge, the program faults.
func TestEachDescriptorReadReadsAShortDescriptorAtItsOwnLength(t *testing.T) {
	t.Parallel()
	path, h := shortFolder(t)
	both := windows.SECURITY_INFORMATION(windows.OWNER_SECURITY_INFORMATION | windows.DACL_SECURITY_INFORMATION)
	for _, r := range []struct {
		name string
		read func() (*windows.SECURITY_DESCRIPTOR, error)
	}{
		{"securityInfo of the owner", func() (*windows.SECURITY_DESCRIPTOR, error) {
			return securityInfo(h, windows.OWNER_SECURITY_INFORMATION)
		}},
		{"securityInfo of the list", func() (*windows.SECURITY_DESCRIPTOR, error) {
			return securityInfo(h, windows.DACL_SECURITY_INFORMATION)
		}},
		{"securityInfo of both", func() (*windows.SECURITY_DESCRIPTOR, error) { return securityInfo(h, both) }},
		{"NamedSecurityInfo", func() (*windows.SECURITY_DESCRIPTOR, error) { return NamedSecurityInfo(path, both) }},
		{"Security", func() (*windows.SECURITY_DESCRIPTOR, error) { return Security(h, true, true) }},
		{"SecurityFromString of a null list", func() (*windows.SECURITY_DESCRIPTOR, error) { return SecurityFromString("D:NO_ACCESS_CONTROL") }},
		{"SecurityFromString of an empty list", func() (*windows.SECURITY_DESCRIPTOR, error) { return SecurityFromString("D:P") }},
		{"SecurityFromString of Administrators' owner", func() (*windows.SECURITY_DESCRIPTOR, error) { return SecurityFromString("O:BA") }},
	} {
		t.Run(r.name, func(t *testing.T) {
			t.Parallel()
			for range shortReads {
				sd, err := r.read()
				isShort(t, sd, err)
			}
		})
	}
	for _, c := range []struct {
		name string
		call func() (bool, error)
	}{
		{"Security and Mine", func() (bool, error) {
			sd, err := Security(h, true, false)
			if err != nil {
				return false, err
			}
			return Mine(sd, false)
		}},
		{"Security and Narrow", func() (bool, error) {
			sd, err := Security(h, false, true)
			if err != nil {
				return false, err
			}
			return Narrow(sd)
		}},
		{"Private", func() (bool, error) { return Private(h) }},
		{"Inherited", func() (bool, error) { return Inherited(h, false) }},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			for range shortReads {
				if ok, err := c.call(); err != nil || ok {
					t.Fatalf("%s of a folder owned by Administrators with a null list: %t, %v, and want false, nil", c.name, ok, err)
				}
			}
		})
	}
}
