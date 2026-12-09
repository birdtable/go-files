package winapi

import "golang.org/x/sys/windows" //nolint:depguard // arch.ports.24: go-files is a platform library and internal/winapi its folder for x/sys (layer-winapi); the preset has no place for a platform library yet

// longName is the length, in UTF-16 units, at which longPath gives a name the \\?\ form: MAX_PATH
// less the 12 a folder's name leaves for an 8.3 name in it, as os counts a name too long.
const longName = windows.MAX_PATH - 12

// longPath answers path as an open by name should pass it, with os's long-path treatment: a path
// whose full form is longName or longer, read by GetFullPathName, as os reads it, is answered in
// that full form with the \\?\ prefix, \\?\UNC\ for a share's \\host\share\..., so the system
// opens it where long paths are off, as os.Open does; a shorter path, one already in the \\?\ or
// \??\ form, a device's \\.\, whose meaning the prefix would change, and one GetFullPathName
// refuses are answered as they are. os adds no prefix where the runtime says the process may use
// long paths; this adds it whatever the runtime says, so the open does not hang on that setting.
func longPath(path string) string {
	sep := func(c byte) bool { return c == '\\' || c == '/' }
	if len(path) >= 4 && (path[:4] == `\??\` || sep(path[0]) && sep(path[1]) && (path[2] == '?' || path[2] == '.') && sep(path[3])) {
		return path
	}
	p, err := windows.UTF16FromString(path)
	if err != nil {
		return path
	}
	if len(p)-1 < longName && len(path) >= 3 && path[1] == ':' && sep(path[2]) {
		return path // a short path from a drive's root, whose full form is no longer
	}
	buf := make([]uint16, len(p)+windows.MAX_PATH)
	for {
		n, err := windows.GetFullPathName(&p[0], uint32(len(buf)), &buf[0], nil) //nolint:gosec // G115: buf is a name's length and MAX_PATH, far under 2^32
		if err != nil {
			return path
		}
		if int(n) < len(buf) {
			buf = buf[:n]
			break
		}
		buf = make([]uint16, n)
	}
	if len(buf) < longName {
		return path
	}
	full := windows.UTF16ToString(buf)
	if sep(full[0]) && sep(full[1]) {
		return `\\?\UNC\` + full[2:]
	}
	return `\\?\` + full
}
