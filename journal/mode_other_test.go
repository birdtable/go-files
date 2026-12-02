//go:build !windows

package journal

// modeBits says a file's permission bits are what decide who reads it, so plant sets a's and want
// reads them back.
const modeBits = true
