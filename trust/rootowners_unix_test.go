//go:build unix

package trust

// rootOwnersWant is the owners RootOwners is to answer on Unix: root's uid alone.
func rootOwnersWant() []string { return []string{rootID} }
