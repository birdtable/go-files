package childtest

import (
	"fmt"
	"io/fs"
	"testing"
)

// carried says of a process, from its /proc files alone, that it carries the mark, that it is
// still in its exec, or neither. One in its exec has no startcode yet, whatever environ gives; one
// whose exec ended between the two reads is read again; and a cleared environment, a zombie, a
// process that is ending, a kernel thread and another account's process are neither, so no run
// waits for them.
//
// What it costs when this fails: a process a test left in its exec is taken as unmarked and runs
// on, or each run waits the whole grace for a process that will never have an environment.
func TestAProcessInItsExecIsUnreadAndOneWithNoEnvironmentIsNot(t *testing.T) {
	t.Parallel()
	stat := func(state string, flags, startcode int) string { return statOf(state, 1, flags, startcode) }
	for _, c := range []carriedRow{
		{"marked", []string{marks}, stat("S", 0, 4096), true, false},
		{"in its exec", []string{""}, stat("R", 0, 0), false, true},
		{"in its exec, its environment half read", []string{other}, stat("R", 0, 0), false, true},
		{"its exec over between the reads", []string{"", marks}, stat("R", 0, 4096), true, false},
		{"another mark or none", []string{other, other}, stat("S", 0, 4096), false, false},
		{"a cleared environment", []string{"", ""}, stat("S", 0, 4096), false, false},
		{"a zombie", []string{""}, stat("Z", 0, 0), false, false},
		{"ending", []string{""}, stat("R", pfExiting, 0), false, false},
		{"a kernel thread", []string{""}, stat("S", pfKthread, 0), false, false},
		{"another account's", nil, stat("S", 0, 1), false, false},
	} {
		c.check(t)
	}
}

// A child of this process that still reads as having the environment this process started with is
// unread, whatever its startcode says: it may have this process's memory yet, from before its exec.
// So is one whose exec starts after that read. One with the mark by the second read is found; and
// one with another environment, another process's child, one that has ended and one that is gone
// are not waited for.
//
// What it costs when this fails: a process a test left is taken as unmarked in the moment before
// its exec, and runs on (4 of 12000 starts, run 51086586197).
func TestAChildThatStillHasThisProcessesEnvironmentIsUnread(t *testing.T) {
	t.Parallel()
	for _, c := range []carriedRow{
		{"before its exec", []string{own, own}, statOf("R", looker, 0, 4096), false, true},
		{"its exec started between the reads", []string{own, ""}, statOf("R", looker, 0, 4096), false, true},
		{"its exec over between the reads", []string{own, marks}, statOf("R", looker, 0, 4096), true, false},
		{"another environment", []string{other, other}, statOf("S", looker, 0, 4096), false, false},
		{"another process's child", []string{own, own}, statOf("S", 1, 0, 4096), false, false},
		{"ended since", []string{own, ""}, statOf("Z", looker, 0, 0), false, false},
		{"gone since", []string{own}, statOf("R", looker, 0, 4096), false, false},
	} {
		c.check(t)
	}
}

// What the rows' processes read as: one with the mark, one with none, and one with the environment
// that looker, the process that looks, started with.
const (
	marks  = "PATH=/bin\x00" + Var + "=planted\x00"
	other  = "PATH=/bin\x00"
	own    = "PATH=/bin\x00HOME=/own\x00"
	looker = 41
)

// A carriedRow is one process as /proc gives it, and what carried must say of it.
type carriedRow struct {
	name            string
	environ         []string // each read's answer in turn; past the last, a read is refused
	stat            string
	carries, unread bool
}

func (c carriedRow) check(t *testing.T) {
	t.Helper()
	n := 0
	carries, unread := carried(func(name string) ([]byte, error) {
		if name == "stat" {
			return []byte(c.stat), nil
		}
		if n == len(c.environ) {
			return nil, fs.ErrPermission
		}
		n++
		return []byte(c.environ[n-1]), nil
	}, func(v string) bool { return v == "planted" }, looker, []byte(own))
	if carries != c.carries || unread != c.unread {
		t.Errorf("%s: carried = %v, unread %v, and want %v, unread %v", c.name, carries, unread, c.carries, c.unread)
	}
}

// statOf is the /proc/<pid>/stat of a process whose name holds a parenthesis and a state.
func statOf(state string, parent, flags, startcode int) string {
	return fmt.Sprintf("42 (a ) Z 1) %s %d 42 42 0 -1 %d 0 0 0 0 0 0 0 0 20 0 1 0 100 0 0 18446744073709551615 %d 0 0", state, parent, flags, startcode)
}
