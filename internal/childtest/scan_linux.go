package childtest

import (
	"bytes"
	"fmt"
	"os"
	"strconv"
)

// scan is each process, but this one, whose environment, read in /proc/<pid>/environ as it
// started, carries a mark match takes. A process gone since /proc was read, another account's,
// a kernel thread and a zombie have no environment to read, and are not one.
func scan(match func(string) bool) ([]proc, error) {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return nil, fmt.Errorf("childtest: reading /proc: %w", err)
	}
	self := os.Getpid()
	var found []proc
	for _, e := range entries {
		pid, err := strconv.Atoi(e.Name())
		if err != nil || pid == self {
			continue
		}
		env, err := os.ReadFile("/proc/" + e.Name() + "/environ")
		if err != nil || !marked(bytes.Split(env, []byte{0}), match) {
			continue
		}
		argv, _ := os.ReadFile("/proc/" + e.Name() + "/cmdline") //nolint:errcheck // empty once it is gone, and the failure says the pid alone
		found = append(found, proc{pid: pid, argv: string(bytes.TrimRight(bytes.ReplaceAll(argv, []byte{0}, []byte{' '}), " "))})
	}
	return found, nil
}
