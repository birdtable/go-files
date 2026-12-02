package trusttest

import (
	"golang.org/x/sys/windows"

	"github.com/birdtable/go-files/internal/winapi"
)

// winapi's descriptor reads, by which this package and its tests read a descriptor at its own
// length and not by x/sys' copy, which reads past the end of a short one. Once go.mod pins an x/sys
// whose copy reads no more than Length() bytes, this file goes with winapi's secinfo_windows.go.

// securityInfo is winapi.SecurityInfo.
func securityInfo(h windows.Handle, info windows.SECURITY_INFORMATION) (*windows.SECURITY_DESCRIPTOR, error) {
	return winapi.SecurityInfo(h, info)
}

// namedSecurityInfo is winapi.NamedSecurityInfo.
func namedSecurityInfo(path string, info windows.SECURITY_INFORMATION) (*windows.SECURITY_DESCRIPTOR, error) {
	return winapi.NamedSecurityInfo(path, info)
}

// securityFromString is winapi.SecurityFromString.
func securityFromString(sddl string) (*windows.SECURITY_DESCRIPTOR, error) {
	return winapi.SecurityFromString(sddl)
}
