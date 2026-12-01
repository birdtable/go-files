package childtest

import (
	"errors"
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"
)

// job is the run's job object, which this process and every process it starts is in. Its handle
// is never closed: the system closes it as the binary ends, and, as the job kills on its close,
// ends each process still in it then, a binary killed at its timeout among them.
var job windows.Handle //nolint:gochecknoglobals // the run's job object, made once by enclose before the tests and held open until the binary ends

// enclose makes the run's job and puts this process in it, so each process it starts from here is
// born in it, and each process those start.
func enclose() error {
	j, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return fmt.Errorf("childtest: a job object for the run: %w", err)
	}
	var info windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	info.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	if _, err := windows.SetInformationJobObject(j, windows.JobObjectExtendedLimitInformation, uintptr(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info))); err != nil { //nolint:gosec // G103: the struct the call reads, as x/sys passes it
		return errors.Join(fmt.Errorf("childtest: setting the run's job to kill on its close: %w", err), windows.CloseHandle(j))
	}
	if err := windows.AssignProcessToJobObject(j, windows.CurrentProcess()); err != nil {
		return errors.Join(fmt.Errorf("childtest: putting the run in its job: %w", err), windows.CloseHandle(j))
	}
	job = j
	return nil
}

// runLeft is the run's job's processes but this one, given grace to end, then killed, each said.
// The marks are not read: Windows keeps no environment one process reads of another's.
func runLeft(func(string) bool) ([]string, error) {
	return ended(members)
}

// processIDList is JOBOBJECT_BASIC_PROCESS_ID_LIST with room for 1024 ids.
type processIDList struct {
	assigned, listed uint32
	ids              [1024]uintptr
}

// members is each process in the run's job but this one.
func members() ([]proc, error) {
	var l processIDList
	err := windows.QueryInformationJobObject(job, windows.JobObjectBasicProcessIdList, uintptr(unsafe.Pointer(&l)), uint32(unsafe.Sizeof(l)), nil) //nolint:gosec // G103: the struct the call writes, as x/sys passes it
	if err != nil && !errors.Is(err, windows.ERROR_MORE_DATA) {
		return nil, fmt.Errorf("childtest: listing the run's job: %w", err)
	}
	self := windows.GetCurrentProcessId()
	var found []proc
	for _, id := range l.ids[:min(int(l.listed), len(l.ids))] {
		if uint32(id) == self { //nolint:gosec // G115: a process id, which is 32 bits
			continue
		}
		found = append(found, proc{pid: int(id), argv: image(uint32(id))}) //nolint:gosec // G115: a process id, which is 32 bits
	}
	return found, nil
}

// image is the path of pid's executable, or what stopped its read.
func image(pid uint32) string {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return "its image unread: " + err.Error()
	}
	defer windows.CloseHandle(h) //nolint:errcheck // a handle only read
	buf := make([]uint16, windows.MAX_LONG_PATH)
	n := uint32(len(buf)) //nolint:gosec // G115: MAX_LONG_PATH, 32767
	if err := windows.QueryFullProcessImageName(h, 0, &buf[0], &n); err != nil {
		return "its image unread: " + err.Error()
	}
	return windows.UTF16ToString(buf[:n])
}

// kill ends pid with exit code 1.
func kill(pid int) error {
	h, err := windows.OpenProcess(windows.PROCESS_TERMINATE, false, uint32(pid)) //nolint:gosec // G115: a process id, which is 32 bits
	if err != nil {
		return err
	}
	return errors.Join(windows.TerminateProcess(h, 1), windows.CloseHandle(h))
}
