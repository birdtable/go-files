package trusttest

import "golang.org/x/sys/windows"

// NamedSecurityInfo is trusttest's read of a descriptor by name at its own length, for its
// external tests, which may import no winapi.
func NamedSecurityInfo(path string, info windows.SECURITY_INFORMATION) (*windows.SECURITY_DESCRIPTOR, error) {
	return namedSecurityInfo(path, info)
}
