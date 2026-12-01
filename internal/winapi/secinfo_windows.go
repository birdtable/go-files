package winapi

import (
	"errors"
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"
)

// The descriptor reads, by advapi32's own procs. golang.org/x/sys v0.50.0's GetSecurityInfo,
// GetNamedSecurityInfo, SecurityDescriptorFromString and BuildSecurityDescriptor, the four callers
// of its copySelfRelativeSecurityDescriptor, copy the descriptor the system allocates at no fewer
// than SECURITY_DESCRIPTOR's 40 bytes, so they read past the end of a shorter one, a null access
// list's 20 bytes or a short owner's 32 to 36, and fault where the system's allocation ends at a
// page's edge. These read it and copy it at its own length, and every go-files package reads a
// descriptor through them. The lines of advapi32 and its procs are excepted from the lint register
// by their source alone, in .golangci.yml. Once go.mod pins an x/sys whose copy reads no more than
// Length() bytes (v0.50.0, the newest at this change, reads 40), this file, its exclusion and the
// descriptor_windows.go files of the packages that call it go, and the reads are x/sys' again.
//
//nolint:gochecknoglobals // the DLL and its procs load once, for every read, as x/sys' own do
var (
	advapi32                 = windows.NewLazySystemDLL("advapi32.dll")
	procGetSecurityInfo      = advapi32.NewProc("GetSecurityInfo")
	procGetNamedSecurityInfo = advapi32.NewProc("GetNamedSecurityInfoW")
	procSecurityFromString   = advapi32.NewProc("ConvertStringSecurityDescriptorToSecurityDescriptorW")
)

// securityInfo is the descriptor of the file or folder open at h, with the parts info names, as
// x/sys' GetSecurityInfo answers it, but read at its own length.
//
//nolint:gosec // G103: the system answers the descriptor by address
func securityInfo(h windows.Handle, info windows.SECURITY_INFORMATION) (*windows.SECURITY_DESCRIPTOR, error) {
	var sd *windows.SECURITY_DESCRIPTOR
	r, _, _ := procGetSecurityInfo.Call(uintptr(h), uintptr(windows.SE_FILE_OBJECT), uintptr(info), 0, 0, 0, 0, uintptr(unsafe.Pointer(&sd))) //nolint:errcheck // GetSecurityInfo answers its error as r, a DWORD in its low 32 bits alone as x/sys' wrapper reads it, and sets no last error
	if uint32(r) != 0 {
		return ownCopy(sd, windows.Errno(uint32(r)))
	}
	return ownCopy(sd, nil)
}

// namedSecurityInfo is the descriptor of the file or folder at path, as securityInfo reads it at a
// handle.
//
//nolint:gosec // G103: the system answers the descriptor by address
func namedSecurityInfo(path string, info windows.SECURITY_INFORMATION) (*windows.SECURITY_DESCRIPTOR, error) {
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	var sd *windows.SECURITY_DESCRIPTOR
	r, _, _ := procGetNamedSecurityInfo.Call(uintptr(unsafe.Pointer(p)), uintptr(windows.SE_FILE_OBJECT), uintptr(info), 0, 0, 0, 0, uintptr(unsafe.Pointer(&sd))) //nolint:errcheck // GetNamedSecurityInfoW answers its error as r, a DWORD in its low 32 bits alone, and sets no last error
	if uint32(r) != 0 {
		return ownCopy(sd, windows.Errno(uint32(r)))
	}
	return ownCopy(sd, nil)
}

// securityFromString is the self-relative descriptor sddl says, as x/sys'
// SecurityDescriptorFromString answers it, but read at its own length.
//
//nolint:gosec // G103: the system answers the descriptor by address
func securityFromString(sddl string) (*windows.SECURITY_DESCRIPTOR, error) {
	p, err := windows.UTF16PtrFromString(sddl)
	if err != nil {
		return nil, err
	}
	var sd *windows.SECURITY_DESCRIPTOR
	ok, _, err := procSecurityFromString.Call(uintptr(unsafe.Pointer(p)), 1, uintptr(unsafe.Pointer(&sd)), 0)
	if uint32(ok) == 0 { // a BOOL, its low 32 bits alone, as x/sys' wrapper reads it
		return ownCopy(sd, fmt.Errorf("the descriptor %q: %w", sddl, err))
	}
	return ownCopy(sd, nil)
}

// ownCopy is the descriptor sd, which the system allocated, copied into Go memory at
// GetSecurityDescriptorLength's length and never read past it, and it frees sd on every path.
// Where failed is not nil, or sd is nil or of no length, it copies nothing and answers an error.
// The copy is at least SECURITY_DESCRIPTOR's size, zero past sd's length, and pointer aligned, so
// x/sys' methods read it as they read a descriptor of their own.
//
//nolint:gosec // G103: the system's descriptor is read at the length it gives, and Go's is laid out as x/sys lays out its own
func ownCopy(sd *windows.SECURITY_DESCRIPTOR, failed error) (*windows.SECURITY_DESCRIPTOR, error) {
	if sd != nil {
		defer windows.LocalFree(windows.Handle(unsafe.Pointer(sd))) //nolint:errcheck // freed once, and nothing reads it after
	}
	switch {
	case failed != nil:
		return nil, failed
	case sd == nil:
		return nil, errors.New("the system answered no security descriptor")
	}
	n := int(sd.Length())
	if n == 0 {
		return nil, errors.New("the system answered a security descriptor of no length")
	}
	const word = int(unsafe.Sizeof(uintptr(0)))
	words := make([]uintptr, (max(n, int(unsafe.Sizeof(windows.SECURITY_DESCRIPTOR{})))+word-1)/word)
	copy(unsafe.Slice((*byte)(unsafe.Pointer(&words[0])), n), unsafe.Slice((*byte)(unsafe.Pointer(sd)), n))
	return (*windows.SECURITY_DESCRIPTOR)(unsafe.Pointer(&words[0])), nil
}

// SecurityInfo is the descriptor of the file or folder open at h, with the parts info names, read
// at its own length.
func SecurityInfo(h windows.Handle, info windows.SECURITY_INFORMATION) (*windows.SECURITY_DESCRIPTOR, error) {
	return securityInfo(h, info)
}

// NamedSecurityInfo is the descriptor of the file or folder at path, with the parts info names, read
// at its own length.
func NamedSecurityInfo(path string, info windows.SECURITY_INFORMATION) (*windows.SECURITY_DESCRIPTOR, error) {
	return namedSecurityInfo(path, info)
}

// SecurityFromString is the self-relative descriptor sddl says, read at its own length.
func SecurityFromString(sddl string) (*windows.SECURITY_DESCRIPTOR, error) {
	return securityFromString(sddl)
}
