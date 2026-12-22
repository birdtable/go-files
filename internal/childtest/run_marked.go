//go:build linux || darwin

package childtest

import (
	"fmt"
	"syscall"
)

// enclose does nothing: the run's processes are found by their marks.
func enclose() error { return nil }

// runLeft is leftover of the run's processes, found by their marks.
func runLeft(match func(string) bool) (left, spare []string, err error) {
	return leftover(match)
}

// onePid is an error unless pid names one process that a test may have started: -1 is every process
// of the account, 0 this process's group, any other below 0 a group, and 1 the system's first.
func onePid(pid int) error {
	if pid <= 1 {
		return fmt.Errorf("childtest: pid %d is not one process of the tests', and is not signalled", pid)
	}
	return nil
}

// kill sends pid SIGKILL, unless onePid refuses it.
func kill(pid int) error {
	if err := onePid(pid); err != nil {
		return err
	}
	return syscall.Kill(pid, syscall.SIGKILL)
}
