//go:build linux || darwin

package childtest

import "syscall"

// enclose does nothing: the run's processes are found by their marks.
func enclose() error { return nil }

// runLeft is leftover of the run's processes, found by their marks.
func runLeft(match func(string) bool) (left, spare []string, err error) {
	return leftover(match)
}

// kill sends pid SIGKILL.
func kill(pid int) error {
	return syscall.Kill(pid, syscall.SIGKILL)
}
