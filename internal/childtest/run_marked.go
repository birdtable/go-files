//go:build linux || darwin

package childtest

import (
	"fmt"
	"syscall" //nolint:depguard // arch.ports.24: kill signals a process no test holds an os.Process of, found by its mark
)

// enclose does nothing: the run's processes are found by their marks.
func enclose() error { return nil }

// runLeft is leftover of the run's processes, found by their marks.
func runLeft(match func(string) bool) (left, spare []string, err error) {
	return leftover(match)
}

// kill sends pid SIGKILL, once killable has taken it.
func kill(pid int) error {
	if err := killable(pid); err != nil {
		return err
	}
	return syscall.Kill(pid, syscall.SIGKILL)
}

// killable is an error for a pid that is not one process's own: -1 is every process the account
// may signal, 0 this process's group, one below -1 another group, and 1 the system's first
// process. It sends nothing, so a test asks it, and never kill, about those.
func killable(pid int) error {
	if pid < 2 {
		return fmt.Errorf("childtest: pid %d is not killed: a pid below 2 is a group, every process of the account, or the system's first", pid)
	}
	return nil
}
