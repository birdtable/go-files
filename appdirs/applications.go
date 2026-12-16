package appdirs

import (
	"errors"
	"fmt"
	"os"
	"path"
	"strings"
)

// Applications is the folders the system goos installs programs in, for the account whose home
// folder is home, with env reading that account's environment, in the order a program looking for
// an installed one searches them: the account's own before the machine's. A nil env reads every
// variable as unset.
//
// On macOS they are ~/Applications, /Applications and /System/Applications, which the system does
// not move. On Windows they are %LOCALAPPDATA%\Programs, or ~\AppData\Local\Programs, as For takes
// LOCALAPPDATA; the native Program Files, %ProgramW6432%, then %ProgramFiles%, then
// C:\Program Files; and %ProgramFiles(x86)%, which only 64-bit Windows sets, left out where env
// gives none. A Program Files variable that is not an absolute path on a drive, a share among them,
// is read as unset, as System reads PROGRAMDATA. On Linux, FreeBSD and the other Unix systems they
// are the folders a desktop finds programs' entries in, as the XDG Base Directory and Desktop Entry
// specifications give them: $XDG_DATA_HOME/applications, or ~/.local/share/applications, then
// <each $XDG_DATA_DIRS entry>/applications, where an entry that is not an absolute path is ignored,
// and /usr/local/share/applications and /usr/share/applications where XDG_DATA_DIRS is unset, empty
// or holds no absolute path. A folder is given once, at its first place.
//
// A home that is not an absolute path for the system is ErrHome, and a system For names no folders
// for ErrSystem. Nothing is made, and nothing on the disk is read: a folder may not be there.
//
// The folders are where to look for a program, and decide nothing about trusting what is found:
// a variable any program of the account sets moves the account's folders and XDG's anywhere.
func Applications(goos, home string, env func(string) string) ([]string, error) {
	k := kindOf(goos)
	if k == noKind {
		return nil, fmt.Errorf("%q: %w", goos, ErrSystem)
	}
	return applications(k, home, env, known{})
}

// HereApplications is Applications on the system it runs on, for the account that runs it, with
// the home os.UserHomeDir gives and os.Getenv, each read once, at the call. On Windows each folder
// is the system's own answer, the known folders UserProgramFiles, ProgramFilesX64 (or ProgramFiles
// where a 32-bit program cannot ask for it), and ProgramFilesX86, and a variable stands in only for
// a folder whose call fails or answers no absolute path. A home the system will not say is ErrHome,
// with its cause, and a system For names no folders for ErrSystem.
func HereApplications() ([]string, error) {
	if thisKind == noKind {
		return nil, fmt.Errorf("the system HereApplications is built for: %w", ErrSystem)
	}
	home, herr := os.UserHomeDir()
	dirs, err := applications(thisKind, home, os.Getenv, knownFolders())
	if herr != nil && errors.Is(err, ErrHome) {
		return nil, fmt.Errorf("%w: %w", err, herr)
	}
	return dirs, err
}

// known is what Windows' known-folder calls answered, each "" where the call failed: the account's
// programs, the native Program Files as a 64-bit program asks for it, Program Files as the running
// program's own build sees it, and the 32-bit Program Files.
type known struct {
	user, x64, files, x86 string
}

// applications is Applications on a system of kind k, with Windows' known folders where k asked.
func applications(k kind, home string, env func(string) string, kf known) ([]string, error) {
	abs := path.IsAbs
	if k == windowsKind {
		abs = windowsAbs
	}
	if !abs(home) {
		return nil, fmt.Errorf("%q: %w", home, ErrHome)
	}
	get := func(key string) string {
		if env == nil {
			return ""
		}
		return env(key)
	}
	switch k {
	case windowsKind:
		return windowsApplications(home, get, kf), nil
	case darwinKind:
		return []string{path.Join(home, "Applications"), "/Applications", "/System/Applications"}, nil
	case xdgKind, noKind:
	}
	data := path.Join(home, ".local", "share")
	if v := get("XDG_DATA_HOME"); path.IsAbs(v) {
		data = v
	}
	var dirs []string
	for e := range strings.SplitSeq(get("XDG_DATA_DIRS"), ":") {
		if path.IsAbs(e) {
			dirs = append(dirs, e)
		}
	}
	if len(dirs) == 0 {
		dirs = []string{"/usr/local/share", "/usr/share"}
	}
	out := []string{path.Join(data, "applications")}
	for _, d := range dirs {
		out = add(out, path.Join(d, "applications"), func(a, b string) bool { return a == b })
	}
	return out, nil
}

// windowsApplications is Windows' three folders: each known folder that is an absolute path, and
// the variables, then the defaults, in place of each that is not.
func windowsApplications(home string, get func(string) string, kf known) []string {
	drive := func(p string) bool {
		return windowsAbs(p) && !strings.HasPrefix(strings.ReplaceAll(p, "/", `\`), `\\`)
	}
	user := kf.user
	if !windowsAbs(user) {
		base := get("LOCALAPPDATA")
		if !windowsAbs(base) {
			base = windowsJoin(home, "AppData", "Local")
		}
		user = windowsJoin(base, "Programs")
	}
	native := kf.x64
	if !drive(native) {
		// A 32-bit program on 64-bit Windows cannot ask for ProgramFilesX64, and its ProgramFiles
		// is the 32-bit folder, so the variable that names the native one stands in.
		native = kf.files
		if !drive(native) || (drive(kf.x86) && strings.EqualFold(native, kf.x86) && drive(get("ProgramW6432"))) {
			native = `C:\Program Files`
			for _, v := range []string{get("ProgramFiles"), get("ProgramW6432")} {
				if drive(v) {
					native = v
				}
			}
		}
	}
	x86 := kf.x86
	if !drive(x86) {
		x86 = get("ProgramFiles(x86)")
	}
	out := []string{windowsFolder(user)}
	out = add(out, windowsFolder(native), strings.EqualFold)
	if drive(x86) {
		out = add(out, windowsFolder(x86), strings.EqualFold)
	}
	return out
}

// windowsFolder is p with Windows' separator, and a drive root kept as its root: "D:" alone is
// drive D's current folder, not its root.
func windowsFolder(p string) string {
	if p = windowsJoin(p); len(p) == 2 && p[1] == ':' {
		return p + `\`
	}
	return p
}

// add is list with dir after it, unless same says list holds it already.
func add(list []string, dir string, same func(a, b string) bool) []string {
	for _, d := range list {
		if same(d, dir) {
			return list
		}
	}
	return append(list, dir)
}
