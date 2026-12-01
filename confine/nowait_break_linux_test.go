//go:build linux

package confine

// breakHeld is the break, not for merge: on Linux the pipe row holds a reader open across the write-open.
const breakHeld = true
