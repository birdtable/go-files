//go:build unix && !linux

package confine

// breakHeld is the break, not for merge: off Linux the pipe row holds no reader.
const breakHeld = false
