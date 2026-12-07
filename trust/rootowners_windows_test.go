//go:build windows

package trust

// rootOwnersWant is the owners RootOwners is to answer on Windows: Administrators, SYSTEM and
// TrustedInstaller, written here apart from trust_windows.go's own list.
func rootOwnersWant() []string { return []string{"S-1-5-32-544", "S-1-5-18", installer} }
