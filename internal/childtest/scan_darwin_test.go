package childtest

import "testing"

// A process whose arguments cannot be read is looked at again unless it is a zombie or on its way
// to be one.
//
// What it costs when this fails: a process a test left in its exec is taken as unmarked and runs
// on, or each run waits the whole grace for a zombie its parent does not reap.
func TestAProcessThatIsEndingIsNotWaitedFor(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name string
		stat int8
		flag int32
		want bool
	}{
		{"running", 2, 0x4004, false},
		{"being made", 1, 0, false},
		{"a zombie", 5, 0x4004, true},
		{"ending", 2, 0x4004 | 0x2000, true},
	} {
		if got := ending(c.stat, c.flag); got != c.want {
			t.Errorf("%s: ending(%d, %#x) = %v, and want %v", c.name, c.stat, c.flag, got, c.want)
		}
	}
}
