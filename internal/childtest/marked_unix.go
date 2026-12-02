//go:build linux || darwin

package childtest

import "strings"

// marked is whether entries, a process's environment as the system keeps it split at its NULs,
// carries a mark match takes in Var.
func marked(entries [][]byte, match func(string) bool) bool {
	for _, e := range entries {
		k, v, ok := strings.Cut(string(e), "=")
		if ok && k == Var && match(v) {
			return true
		}
	}
	return false
}
