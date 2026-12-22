package childtest

import (
	"bytes"
	"fmt"
	"os"

	"golang.org/x/sys/unix"
)

// scan is each process of this account, but this one, whose environment, read by sysctl's
// kern.procargs2 as it started, carries a mark match takes, and each that runs and gives no
// arguments yet, unread. A process gone since the list was read is unread at that look and not
// listed at the next, and a zombie, whose arguments are gone, is neither.
func scan(match func(string) bool) (look, error) {
	procs, err := unix.SysctlKinfoProcSlice("kern.proc.uid", os.Getuid())
	if err != nil {
		return look{}, fmt.Errorf("childtest: listing this account's processes: %w", err)
	}
	self := os.Getpid()
	var seen look
	for _, p := range procs {
		pid := int(p.Proc.P_pid)
		if pid <= 0 || pid == self {
			continue
		}
		// kern.procargs2 is argc as 4 bytes, then the executable's path, the arguments and the
		// environment, each ended by a NUL, with NULs between the path and the arguments.
		args, err := unix.SysctlRaw("kern.procargs2", pid)
		if err != nil || len(args) < 4 {
			if !ending(p.Proc.P_stat, p.Proc.P_flag) {
				seen.unread = append(seen.unread, pid)
			}
			continue
		}
		entries := bytes.Split(args[4:], []byte{0})
		if !marked(entries, match) {
			continue
		}
		seen.found = append(seen.found, proc{pid: pid, argv: string(entries[0]), exe: string(entries[0])})
	}
	return seen, nil
}

// sys/proc.h's state of a zombie, and its flag of a process that is ending.
const (
	sZomb  = 5
	pWExit = 0x00002000
)

// ending is whether a process of that state and those flags is a zombie or on its way to be one:
// its arguments are gone, and will not be back.
func ending(stat int8, flag int32) bool {
	return stat == sZomb || flag&pWExit != 0
}
