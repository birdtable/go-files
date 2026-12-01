package childtest

import "syscall"

// deathsig is a, or new attributes where a is nil, with SIGKILL as the signal the child is sent when
// the thread that started it ends: the test binary killed, as hatch's hang guard and go test's
// timeout do, with no cleanup run. A signal the test chose is kept. Linux alone has it; the child
// of a Marked child is the scan's, and the job's on Windows.
func deathsig(a *syscall.SysProcAttr) *syscall.SysProcAttr {
	if a == nil {
		a = &syscall.SysProcAttr{}
	}
	if a.Pdeathsig == 0 {
		a.Pdeathsig = syscall.SIGKILL
	}
	return a
}
