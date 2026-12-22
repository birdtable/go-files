package childtest

import (
	"bytes"
	"fmt"
	"os"
	"strconv"
	"strings"
)

// scan is each process, but this one, whose environment, read in /proc/<pid>/environ as it
// started, carries a mark match takes, and each still in its exec, unread. A process gone since
// /proc was read, another account's, a kernel thread and a zombie have no environment to read,
// and are neither.
func scan(match func(string) bool) (look, error) {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return look{}, fmt.Errorf("childtest: reading /proc: %w", err)
	}
	self := os.Getpid()
	var seen look
	for _, e := range entries {
		pid, err := strconv.Atoi(e.Name())
		if err != nil || pid == self {
			continue
		}
		read := func(name string) ([]byte, error) {
			return os.ReadFile("/proc/" + e.Name() + "/" + name) //nolint:gosec // G304: a process's own files, in /proc
		}
		carries, unread := carried(read, match)
		if unread {
			seen.unread = append(seen.unread, pid)
		}
		if !carries {
			continue
		}
		argv, _ := read("cmdline") //nolint:errcheck // empty once it is gone, and the failure says the pid alone
		seen.found = append(seen.found, fromCmdline(pid, argv))
	}
	return seen, nil
}

// carried is whether the process whose /proc files read gives carries a mark match takes, or is
// still in its exec, so that its environment cannot be read yet. An environment read without the
// mark is read once more after stat has said the exec is past: it may have ended between the two.
func carried(read func(name string) ([]byte, error), match func(string) bool) (carries, unread bool) {
	env, err := read("environ")
	if err != nil {
		return false, false
	}
	if marked(bytes.Split(env, []byte{0}), match) {
		return true, false
	}
	stat, err := read("stat")
	if err != nil {
		return false, false
	}
	if inExec(string(stat)) {
		return false, true
	}
	env, err = read("environ")
	return err == nil && marked(bytes.Split(env, []byte{0}), match), false
}

// The flags of /proc/<pid>/stat, include/linux/sched.h's, of a process that has no environment
// and will have none: one that is ending, and a kernel thread.
const (
	pfExiting = 0x00000004
	pfKthread = 0x00200000
)

// inExec is whether stat, a process's /proc/<pid>/stat, is that of one in the middle of its exec.
// The kernel gives it its new memory first, closes its close-on-exec files, which ends the wait of
// the Start that made it, then says where its environment is, and only then where its code starts:
// until that last step startcode reads 0, and environ reads empty. A process with an empty
// environment has a startcode, and another account's reads 1.
func inExec(stat string) bool {
	// The fields after the name, which is in parentheses and may hold any byte: the state is the
	// line's third, the flags its ninth and startcode its 26th.
	f := strings.Fields(stat[strings.LastIndexByte(stat, ')')+1:])
	if len(f) < 24 || f[0] == "Z" || f[0] == "X" {
		return false
	}
	flags, err := strconv.ParseUint(f[6], 10, 64)
	return err == nil && flags&(pfExiting|pfKthread) == 0 && f[23] == "0"
}
