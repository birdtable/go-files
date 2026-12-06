package trusttest

import "golang.org/x/sys/windows"

// NamedSecurityInfo is trusttest's read of a descriptor by name at its own length, for its
// external tests, which may import no winapi.
func NamedSecurityInfo(path string, info windows.SECURITY_INFORMATION) (*windows.SECURITY_DESCRIPTOR, error) {
	return namedSecurityInfo(path, info)
}

// SecurityFromString is trusttest's descriptor from SDDL, for its external tests to give a name a
// list.
func SecurityFromString(sddl string) (*windows.SECURITY_DESCRIPTOR, error) {
	return securityFromString(sddl)
}

// NotRead is what Deny's put says of a name that holds a file other than the one whose list it
// read, for its external tests to find in what a test said.
func NotRead() string { return errNotRead.Error() }
