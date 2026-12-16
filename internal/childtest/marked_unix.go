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

// fromCmdline is the process pid whose command line, as Linux's /proc/<pid>/cmdline gives it, is
// raw: each argument ended by a NUL. Its executable is the first argument alone, as an argument
// after it may carry a slash, which filepath.Base of the whole line takes for the name's start
// (go-files#206's run 49810301295, ubuntu-24.04-arm).
func fromCmdline(pid int, raw []byte) proc {
	line := string(raw)
	exe, _, _ := strings.Cut(line, "\x00")
	return proc{pid: pid, argv: strings.TrimRight(strings.ReplaceAll(line, "\x00", " "), " "), exe: exe}
}
