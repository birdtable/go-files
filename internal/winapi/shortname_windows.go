package winapi

import (
	"unsafe"

	"golang.org/x/sys/windows" //nolint:depguard // arch.ports.24: go-files is a platform library and internal/winapi its folder for x/sys (layer-winapi); the preset has no place for a platform library yet
)

// fileAlternateNameInformation is FileAlternateNameInformation, which x/sys does not name.
const fileAlternateNameInformation = 21

// alternateName is FILE_NAME_INFORMATION with room for one name, which x/sys does not name.
type alternateName struct {
	length uint32 // in bytes
	name   [windows.MAX_PATH]uint16
}

// ShortName is the 8.3 name of the file open at h, its last name alone. It asks the handle, where
// GetShortPathName opens each name of a path again, and by opens that do not pass Identify. An error
// is the system's, as for a file whose volume made it no such name.
func ShortName(h windows.Handle) (string, error) {
	var a alternateName
	err := windows.NtQueryInformationFile(h, &windows.IO_STATUS_BLOCK{}, (*byte)(unsafe.Pointer(&a)), uint32(unsafe.Sizeof(a)), fileAlternateNameInformation) //nolint:gosec // G103: the pointer is to a, a FILE_NAME_INFORMATION, for the one call
	if err != nil {
		return "", Dos(err)
	}
	return windows.UTF16ToString(a.name[:min(int(a.length/2), len(a.name))]), nil
}
