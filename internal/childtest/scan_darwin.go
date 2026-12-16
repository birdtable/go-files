package childtest

import (
	"bytes"
	"fmt"
	"os"

	"golang.org/x/sys/unix"
)

// scan is each process of this account, but this one, whose environment, read by sysctl's
// kern.procargs2 as it started, carries a mark match takes. A process gone since the list was
// read, and a zombie, whose arguments are gone, are not one.
func scan(match func(string) bool) ([]proc, error) {
	procs, err := unix.SysctlKinfoProcSlice("kern.proc.uid", os.Getuid())
	if err != nil {
		return nil, fmt.Errorf("childtest: listing this account's processes: %w", err)
	}
	self := os.Getpid()
	var found []proc
	for _, p := range procs {
		pid := int(p.Proc.P_pid)
		if pid <= 0 || pid == self {
			continue
		}
		// kern.procargs2 is argc as 4 bytes, then the executable's path, the arguments and the
		// environment, each ended by a NUL, with NULs between the path and the arguments.
		args, err := unix.SysctlRaw("kern.procargs2", pid)
		if err != nil || len(args) < 4 {
			continue
		}
		entries := bytes.Split(args[4:], []byte{0})
		if !marked(entries, match) {
			continue
		}
		found = append(found, proc{pid: pid, argv: string(entries[0]), exe: string(entries[0])})
	}
	return found, nil
}
