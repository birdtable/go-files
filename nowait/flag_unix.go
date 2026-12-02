//go:build unix

package nowait

import "syscall"

// noWait opens a pipe at the name with no wait for its other end, so an open never hangs on one;
// a regular file or a folder reads and writes as without.
const noWait = syscall.O_NONBLOCK

// noTerminal is the flag Read adds to Open's: a terminal at the name, which Read refuses, never
// becomes the caller's controlling terminal by the open, as it would for a session leader that has
// none.
const noTerminal = 0 // break: the flag dropped, as before the fix
