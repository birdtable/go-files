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
	const marks, other = "PATH=/bin\x00" + Var + "=planted\x00", "PATH=/bin\x00"
	stat := func(state string, flags, startcode int) string {
		return fmt.Sprintf("41 (a ) Z 1) %s 1 41 41 0 -1 %d 0 0 0 0 0 0 0 0 20 0 1 0 100 0 0 18446744073709551615 %d 0 0", state, flags, startcode)
	}
	for _, c := range []struct {
		name            string
		environ         []string // each read's answer in turn; none is a read refused
		stat            string
		carries, unread bool
	}{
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
		}, func(v string) bool { return v == "planted" })
		if carries != c.carries || unread != c.unread {
			t.Errorf("%s: carried = %v, unread %v, and want %v, unread %v", c.name, carries, unread, c.carries, c.unread)
		}
	}
}
