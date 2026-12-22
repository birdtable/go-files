package childtest

import (
	"bytes"
	"fmt"
	"os"
	"strconv"
	"strings"
)

// ownEnv is the environment this process started with, which never changes. It is read before any
// test runs, as a test in a mount namespace of its own may mount over /proc, and the scan after it
// then finds no process there, and is no error.
var ownEnv, errOwnEnv = os.ReadFile("/proc/self/environ") //nolint:gochecknoglobals // read once, before the tests, and never set again

// scan is each process, but this one, whose environment, read in /proc/<pid>/environ as it
// started, carries a mark match takes, and each not yet past its exec, unread. A process gone since
// /proc was read, another account's, a kernel thread and a zombie have no environment to read,
// and are neither.
func scan(match func(string) bool) (look, error) {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return look{}, fmt.Errorf("childtest: reading /proc: %w", err)
	}
	if errOwnEnv != nil {
		return look{}, fmt.Errorf("childtest: reading this process's own environment: %w", errOwnEnv)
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
		carries, unread := carried(read, match, self, ownEnv)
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

// carried is whether the process whose /proc files read gives carries a mark match takes, or is not
// yet past its exec, so that its environment cannot be read yet. An environment read without the
// mark is read once more after stat has said the exec is past: it may have ended between the two.
// A child of this process, self, whose environment first read as own, the one this process started
// with, is unread too: it may still have this process's memory, from before its exec. It is the
// first read that says so, as the exec may start after it.
func carried(read func(name string) ([]byte, error), match func(string) bool, self int, own []byte) (carries, unread bool) {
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
	again, err := read("environ")
	if err != nil {
		return false, false
	}
	if marked(bytes.Split(again, []byte{0}), match) {
		return true, false
	}
	return false, childOf(string(stat), self) && bytes.Equal(env, own)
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
	f := running(stat)
	return f != nil && f[23] == "0"
}

// childOf is whether stat, a process's /proc/<pid>/stat, is that of a child of the process parent.
func childOf(stat string, parent int) bool {
	f := running(stat)
	return f != nil && f[1] == strconv.Itoa(parent)
}

// running is the fields of stat, a process's /proc/<pid>/stat, from its state on, and none for a
// process that has no environment and will have none. They are read after the name, which is in
// parentheses and may hold any byte: the state is the line's third field, the parent its fourth,
// the flags its ninth and startcode its 26th.
func running(stat string) []string {
	f := strings.Fields(stat[strings.LastIndexByte(stat, ')')+1:])
	if len(f) < 24 || f[0] == "Z" || f[0] == "X" {
		return nil
	}
	if flags, err := strconv.ParseUint(f[6], 10, 64); err != nil || flags&(pfExiting|pfKthread) != 0 {
		return nil
	}
	return f
}
