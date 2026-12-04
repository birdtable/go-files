//go:build linux || darwin || freebsd

package confine

import "testing"

// ownerOnlyFolders is nothing off Windows, where a folder's mode, which the test compares, is its
// whole access.
func ownerOnlyFolders(*testing.T, string, []string) {}
