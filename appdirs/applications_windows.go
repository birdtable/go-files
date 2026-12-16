package appdirs

import "golang.org/x/sys/windows"

// knownFolders is what HereApplications asks the system for each folder on Windows: the known
// folders, asked without checking that each is there, each "" where its call fails, so
// Applications' variables stand in for that one alone.
func knownFolders() known {
	ask := func(id *windows.KNOWNFOLDERID) string {
		p, err := windows.KnownFolderPath(id, windows.KF_FLAG_DONT_VERIFY)
		if err != nil {
			return ""
		}
		return p
	}
	return known{
		user:  ask(windows.FOLDERID_UserProgramFiles),
		x64:   ask(windows.FOLDERID_ProgramFilesX64),
		files: ask(windows.FOLDERID_ProgramFiles),
		x86:   ask(windows.FOLDERID_ProgramFilesX86),
	}
}
