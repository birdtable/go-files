//go:build linux || darwin

package childtest

import "testing"

// The pid is checked apart from the kill, so this test sends no signal whatever the check answers.
//
// What it costs when this fails: a pid of -1, as a released process answers, is signalled, which
// ends every process of the account; or 0, which ends the test's own group.
func TestNoSignalGoesToAPidThatNamesNoOneProcess(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		pid int
		ok  bool
	}{{-4182, false}, {-2, false}, {-1, false}, {0, false}, {1, false}, {2, true}, {4182, true}} {
		if err := onePid(c.pid); (err == nil) != c.ok {
			t.Errorf("the check of pid %d answers %v, and want it taken: %t", c.pid, err, c.ok)
		}
	}
}
