//go:build !linux

package trusttest

import "testing"

// again is empty: off Linux, BindRun runs nothing again.
type again struct{}

// runAgain runs nothing again: off Linux, BindRun is Bind, then body.
func runAgain(_ testing.TB, h hook) bool {
	_ = h.again // empty: a test of the package changes nothing in a run again off Linux
	return false
}
