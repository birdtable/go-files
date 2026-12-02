//go:build !linux

package trust

import "context"

// ownGroup is none off Linux: macOS's primary group is staff, which every account shares, Windows
// keeps no group on a name, and Path refuses every name on the other Unix systems.
func ownGroup() (uint32, bool, error) { return 0, false, nil }

// ownGroupContext is none off Linux, as ownGroup is, reading nothing.
func ownGroupContext(context.Context) (uint32, bool, error) { return 0, false, nil }
