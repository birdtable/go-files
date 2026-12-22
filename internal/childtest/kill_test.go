//go:build linux || darwin

package childtest

import (
	"strconv"
	"strings"
	"testing"
)

// killable refuses a pid below 2, naming it, and takes 2. It sends nothing: no test gives kill one
// of these numbers, as with the guard gone kill would send the signal.
//
// What it costs when this fails: a pid read wrong, as -1 or 0, ends every process of the account
// that runs the tests, or the tests' own group.
func TestAPidBelowTwoIsNeverKilled(t *testing.T) {
	t.Parallel()
	for _, pid := range []int{-2, -1, 0, 1} {
		if err := killable(pid); err == nil || !strings.Contains(err.Error(), "pid "+strconv.Itoa(pid)+" ") {
			t.Errorf("killable(%d) = %v, and want an error that names the pid", pid, err)
		}
	}
	if err := killable(2); err != nil {
		t.Errorf("killable(2) = %v, and want it taken", err)
	}
}
