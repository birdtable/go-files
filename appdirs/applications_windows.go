package appdirs

import (
	"errors"
	"fmt"
	"os"

	"golang.org/x/sys/windows"
)

// hereApplications is HereApplications on Windows: the system's known folders, asked without
// checking that each is there, and Applications' variables in place of each call that fails.
func hereApplications() ([]string, error) {
	ask := func(id *windows.KNOWNFOLDERID) string {
		p, err := windows.KnownFolderPath(id, windows.KF_FLAG_DONT_VERIFY)
		if err != nil {
			return ""
		}
		return p
	}
	kf := known{
		user:  ask(windows.FOLDERID_UserProgramFiles),
		x64:   ask(windows.FOLDERID_ProgramFilesX64),
		files: ask(windows.FOLDERID_ProgramFiles),
		x86:   ask(windows.FOLDERID_ProgramFilesX86),
	}
	home, herr := os.UserHomeDir()
	dirs, err := applications(windowsKind, home, os.Getenv, kf)
	if herr != nil && errors.Is(err, ErrHome) {
		return nil, fmt.Errorf("%w: %w", err, herr)
	}
	return dirs, err
}
