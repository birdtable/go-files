//go:build !unix && !windows

package nowait

// noTerminal is nothing: no system here makes a terminal a process's own by an open. Windows has
// none, Read's open there being its own.
const noTerminal = 0
