package appdirs

import "github.com/birdtable/go-files/internal/winapi"

// knownFolders is what HereApplications asks the system for each folder on Windows: the known
// folders winapi.ProgramFolders asks for, each "" where its call fails, so Applications' variables
// stand in for that one alone.
func knownFolders() known {
	var k known
	k.user, k.x64, k.files, k.x86 = winapi.ProgramFolders()
	return k
}
