//go:build !windows

package appdirs

// knownFolders is what HereApplications asks the system for each folder: on each system but
// Windows there is no such call, so nothing, and Applications' own folders stand.
func knownFolders() known { return known{} }
