package childtest

import (
	"errors"
	"fmt"
	"time"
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
func runLeft(func(string) bool) (left, spare []string, err error) {
	left, err = ended(func() (look, error) {
		found, err := members()
		return look{found: found}, err
	}, kill)
	return left, nil, err
}

// processIDList is JOBOBJECT_BASIC_PROCESS_ID_LIST with room for 1024 ids.
type processIDList struct {
	assigned, listed uint32
	ids              [1024]uintptr
}

// accounting is JOBOBJECT_BASIC_ACCOUNTING_INFORMATION, of which the job's count of its active
// processes is read: the times, the page faults and the total before it, and the terminated count
// after it, keep its layout.
type accounting struct {
	_, _, _, _ int64
	_, _       uint32
	active     uint32
	_          uint32
}

// listTries is how many times members reads the job's list while it holds fewer processes than the
// job counts active, poll apart. The list can lag the count: on windows-latest, under -race, a
// process that had outlived its parent was counted active and not yet listed, and the next read
// listed it.
const listTries = 50

// members is each process in the run's job but this one, read once the list holds as many as the
// job counts active; a list still short after listTries reads is an error, not a run with none left.
func members() ([]proc, error) {
	var l processIDList
	for try := 1; ; try++ {
		var a accounting
		if err := windows.QueryInformationJobObject(job, windows.JobObjectBasicAccountingInformation, uintptr(unsafe.Pointer(&a)), uint32(unsafe.Sizeof(a)), nil); err != nil { //nolint:gosec // G103: the struct the call writes, as x/sys passes it
			return nil, fmt.Errorf("childtest: counting the run's job: %w", err)
		}
		l = processIDList{}
		err := windows.QueryInformationJobObject(job, windows.JobObjectBasicProcessIdList, uintptr(unsafe.Pointer(&l)), uint32(unsafe.Sizeof(l)), nil) //nolint:gosec // G103: the struct the call writes, as x/sys passes it
		if err != nil && !errors.Is(err, windows.ERROR_MORE_DATA) {
			return nil, fmt.Errorf("childtest: listing the run's job: %w", err)
		}
		if l.listed >= min(a.active, uint32(len(l.ids))) {
			break
		}
		if try == listTries {
			return nil, fmt.Errorf("childtest: the run's job counts %d processes active and lists %d, after %d reads", a.active, l.listed, listTries)
		}
		time.Sleep(poll)
	}
	self := windows.GetCurrentProcessId()
	var found []proc
	for _, id := range l.ids[:min(int(l.listed), len(l.ids))] {
		if uint32(id) == self { //nolint:gosec // G115: a process id, which is 32 bits
			continue
		}
		exe := image(uint32(id)) //nolint:gosec // G115: a process id, which is 32 bits
		found = append(found, proc{pid: int(id), argv: exe, exe: exe})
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
