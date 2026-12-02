//go:build darwin || freebsd

package confine

import "golang.org/x/sys/unix"

// searchOnly is O_SEARCH: a folder the walk holds is opened to search, which needs no right to read
// it.
const searchOnly = unix.O_SEARCH
