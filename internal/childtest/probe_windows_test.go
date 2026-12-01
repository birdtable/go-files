package childtest

import (
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"
)

// A probe of the run's job for the planted run, on a branch that never lands.
func probe(pid int) string {
	isIn := windows.NewLazySystemDLL("kernel32.dll").NewProc("IsProcessInJob")
	in := func(h, j windows.Handle) string {
		var b int32
		r, _, err := isIn.Call(uintptr(h), uintptr(j), uintptr(unsafe.Pointer(&b)))
		if r == 0 {
			return "err " + err.Error()
		}
		return fmt.Sprint(b != 0)
	}
	var acct struct {
		user, kernel, periodUser, periodKernel int64
		faults, total, active, terminated      uint32
	}
	aerr := windows.QueryInformationJobObject(job, windows.JobObjectBasicAccountingInformation, uintptr(unsafe.Pointer(&acct)), uint32(unsafe.Sizeof(acct)), nil)
	m, merr := members()
	s := fmt.Sprintf("probe: job %v; self in job %s; accounting total %d active %d terminated %d (%v); members %v (%v)",
		job, in(windows.CurrentProcess(), job), acct.total, acct.active, acct.terminated, aerr, m, merr)
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		return s + fmt.Sprintf("; linger pid %d unopened: %v", pid, err)
	}
	defer windows.CloseHandle(h)
	var code uint32
	cerr := windows.GetExitCodeProcess(h, &code)
	return s + fmt.Sprintf("; linger pid %d exit code %d (%v, 259 is running); in the run's job %s; in any job %s; image %s",
		pid, code, cerr, in(h, job), in(h, 0), image(uint32(pid)))
}
