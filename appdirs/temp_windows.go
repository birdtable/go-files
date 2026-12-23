//go:build windows

package appdirs

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows"

	"github.com/birdtable/go-files/internal/winapi"
	"github.com/birdtable/go-files/trust"
)

// tempName is the folder of app under the account's own temp folder.
func tempName(app string) string { return app }

// realPath is the path of what p names, every link and junction on its way resolved: the name is
// opened through its reparse points, and the system names the file the handle is open on.
// filepath.EvalSymlinks does not serve: since Go 1.23 os reads a junction as no link, so it keeps one.
func realPath(p string) (string, error) {
	name, err := windows.UTF16PtrFromString(p)
	if err != nil {
		return "", &fs.PathError{Op: "open", Path: p, Err: err}
	}
	h, err := winapi.CreateFile(name, windows.FILE_READ_ATTRIBUTES, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS)
	if err != nil {
		return "", &fs.PathError{Op: "open", Path: p, Err: err}
	}
	got, err := finalPath(h)
	if cerr := windows.CloseHandle(h); cerr != nil && err == nil {
		return "", &fs.PathError{Op: "close", Path: p, Err: cerr}
	}
	if err != nil {
		return "", &fs.PathError{Op: "GetFinalPathNameByHandle", Path: p, Err: err}
	}
	return got, nil
}

// finalPath is the system's path of the file open at h, with its drive letter (flags 0:
// FILE_NAME_NORMALIZED and VOLUME_NAME_DOS), its buffer grown to the length the system asks for.
func finalPath(h windows.Handle) (string, error) {
	size := uint32(windows.MAX_PATH)
	for {
		buf := make([]uint16, size)
		n, err := windows.GetFinalPathNameByHandle(h, &buf[0], size, 0)
		if err != nil {
			return "", err
		}
		if n < size {
			return dosPath(windows.UTF16ToString(buf[:n])), nil
		}
		size = n
	}
}

// dosPath is a final path without the \\?\ prefix the system gives it: \\?\C:\x is C:\x, and
// \\?\UNC\host\share\x is \\host\share\x.
func dosPath(p string) string {
	if rest, ok := strings.CutPrefix(p, `\\?\UNC\`); ok {
		return `\\` + rest
	}
	return strings.TrimPrefix(p, `\\?\`)
}

// newFolder makes the temp folder dir with the owner-only access list (winapi.MakeFolder), which what
// is made in it inherits. A volume that keeps no access lists is refused with ErrNoAccessList.
// listless takes every volume as one (temp).
func newFolder(dir string, listless bool) error {
	return winapi.MakeFolder(winapi.OpenFolder, dir, winapi.Listless{Err: ErrNoAccessList, Test: listless})
}

// systemTemps is the system's own temp folder for TempRoots, <Windows>\Temp; none where
// the system does not name its folder.
func systemTemps() []string {
	win, err := windows.GetSystemWindowsDirectory()
	if err != nil {
		return nil
	}
	return []string{filepath.Join(win, "Temp")}
}

// spellings is the clean path dir as written, and with its links resolved where they do, each in its
// long and its 8.3 form too. A path that names a device or a pipe is opened by nothing.
func spellings(dir string) []string {
	if notDevice("temp", dir) != nil {
		return []string{dir}
	}
	dir = rooted(dir)
	long, short := forms(dir)
	all := []string{dir, long, short}
	if real, err := realPath(dir); err == nil {
		real = rooted(real)
		_, short := forms(real) // real is the long form already
		all = append(all, real, short)
	}
	return all
}

// rooted is the clean path dir, with its \ where it is a bare share: filepath.Dir of \\host\share\x is
// \\host\share\, which is what Holds compares.
func rooted(dir string) string {
	if filepath.VolumeName(dir) == dir {
		return dir + `\`
	}
	return dir
}

// forms is the clean, absolute path dir with each of its names in its long form, and with each in its
// 8.3 form, its links kept as links. A name that is not there, or has no such form, is as written.
// A volume's root, a bare share among them, has no name to give another form, and forms opens nothing for it.
func forms(dir string) (long, short string) {
	volume := filepath.VolumeName(dir)
	rest := strings.TrimPrefix(dir[len(volume):], `\`)
	if rest == "" {
		return dir, dir
	}
	at := volume + `\`
	long, short = at, at
	for name := range strings.SplitSeq(rest, `\`) {
		at = filepath.Join(at, name)
		l, s := lastNames(at, name)
		long, short = filepath.Join(long, l), filepath.Join(short, s)
	}
	return long, short
}

// lastNames is the last name of path, written name, in its long and its 8.3 form. The file is opened
// for its attributes alone, a link as itself, by an open that lets no pipe's server act as the
// caller, and both names are the handle's: GetLongPathName and GetShortPathName open by name without
// that.
func lastNames(path, name string) (long, short string) {
	f, err := winapi.OpenPath(path, false)
	if err != nil {
		return name, name
	}
	defer f.Close() //nolint:errcheck // a handle opened for attributes alone writes nothing a failed close could lose
	long, short = name, name
	h := windows.Handle(f.Fd())
	if p, err := finalPath(h); err == nil && filepath.Dir(p) != p {
		long = filepath.Base(p)
	}
	if s, err := winapi.ShortName(h); err == nil && s != "" {
		short = s
	}
	return long, short
}

// sameText is whether two clean paths are one, by their text: Windows' names ignore case. EqualFold
// also takes for one a few letters Windows keeps apart, as k and the Kelvin sign, which Holds, that
// decides nothing about safety, may do.
func sameText(a, b string) bool { return strings.EqualFold(a, b) }

// shortDir is Temp's folder name, whatever room is: Windows has no /tmp to fall to. A caller that
// binds a Unix socket there measures the answer itself.
func shortDir(name string, _ int, w trust.Who) (string, error) {
	return tempDir(os.TempDir(), name, w)
}
