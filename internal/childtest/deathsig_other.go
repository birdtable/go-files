//go:build !linux

package childtest

import "syscall"

// deathsig is a: no system but Linux sends a child a signal when its parent ends.
func deathsig(a *syscall.SysProcAttr) *syscall.SysProcAttr { return a }
