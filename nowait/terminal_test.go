//go:build linux || darwin

package nowait_test

import (
	"io/fs"
	"os"
	"os/exec" //nolint:depguard // cli.process.1: the test starts this test binary again as a session leader with no terminal; the module has no runner
	"syscall"
	"testing"
)

// Read of a terminal, by a session leader that has none, refuses it with ErrNotRegular and leaves
// the process with no terminal: the open does not make it the process's controlling terminal, so
// /dev/tty fails to open after it (terminalHelper).
//
// What it costs when this fails: a service, a container's first process, or anything started
// through setsid, that reads a name another account chose takes that account's terminal for its
// own, and the account that holds the master stops it with a control byte, hangs it up by a close,
// and is what it finds at /dev/tty.
func TestReadOfATerminalLeavesTheCallerWithoutOne(t *testing.T) {
	t.Parallel()
	master, slave, err := newTerminal()
	if err != nil {
		t.Fatalf("a pty to read: %v", err)
	}
	defer master.Close()
	if fi, err := os.Stat(slave); err != nil || fi.Mode().Type() != fs.ModeDevice|fs.ModeCharDevice {
		t.Fatalf("the pty's slave %s is %v (%v), and want a terminal", slave, fi, err)
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), exe, terminalHelperArg, slave) //nolint:gosec // this test binary again, with the slave's path
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Errorf("the helper, started as a session leader with no terminal: %v\n%s", err, out)
	}
}
