//go:build unix && (!darwin || osusergo)

package confine

// beyondCred is none. Here getgroups answers every group the kernel's credential holds, and the
// kernel asks about no other. On macOS under osusergo, os/user reads /etc/group and not the
// directory service the kernel asks, so the groups getgroups answers, at most 16, are all
// MkdirGroup takes there.
func beyondCred() ([]int, error) { return nil, nil }
