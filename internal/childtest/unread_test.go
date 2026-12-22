package childtest

import (
	"slices"
	"testing"
	"testing/synctest"
)

// looks gives list's answers in turn, the last again and again, and counts them.
func looks(n *int, answers ...look) func() (look, error) {
	return func() (look, error) {
		a := answers[min(*n, len(answers)-1)]
		*n++
		return a, nil
	}
}

// A process whose environment cannot be read at the first look, as one still in its exec has none
// to read, is looked at again, and is found once its mark is read: by the check, which gives it to
// the kill, and by the one look Marked takes. The grace passes in the bubble's own time.
//
// What it costs when this fails: a run that left a process in its exec passes, and the process
// runs on (run 51063267958, ubuntu-24.04-arm).
func TestAProcessUnreadAtFirstIsFoundOnceItsMarkIsRead(t *testing.T) {
	t.Parallel()
	late := proc{pid: 41, argv: "late", exe: "late"}
	t.Run("by the check", func(t *testing.T) {
		t.Parallel()
		synctest.Test(t, func(t *testing.T) {
			var n int
			var killed []int
			list := looks(&n, look{unread: []int{41}}, look{unread: []int{41}}, look{found: []proc{late}})
			said, err := ended(func() (look, error) {
				if len(killed) > 0 {
					return look{}, nil
				}
				return list()
			}, func(pid int) error { killed = append(killed, pid); return nil })
			if err != nil || !slices.Equal(killed, []int{41}) || !slices.Equal(said, []string{"pid 41 (late), killed"}) {
				t.Errorf("the check kills %v and says %q, %v, and want pid 41 killed and said", killed, said, err)
			}
		})
	})
	t.Run("by one look", func(t *testing.T) {
		t.Parallel()
		synctest.Test(t, func(t *testing.T) {
			var n int
			found, err := settle(looks(&n, look{unread: []int{41}}, look{found: []proc{late}}), func([]proc) bool { return true })
			if err != nil || !slices.Equal(found, []proc{late}) || n != 2 {
				t.Errorf("it finds %v, %v, in %d looks, and want pid 41 at the second", found, err, n)
			}
		})
	})
}

// A process whose environment cannot be read to the end of the grace is passed over: it is not
// given to the kill, alone or beside one that is, and a run that left nothing else passes.
//
// What it costs when this fails: the check kills a process of the account that no test started.
func TestAProcessUnreadToTheEndIsNeverKilled(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name string
		seen look
		want []int
	}{
		{"alone", look{unread: []int{42}}, nil},
		{"beside a marked one", look{found: []proc{{pid: 41}}, unread: []int{42}}, []int{41}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				var killed []int
				said, err := ended(func() (look, error) { return c.seen, nil }, func(pid int) error { killed = append(killed, pid); return nil })
				if err != nil || !slices.Equal(killed, c.want) || len(said) != len(c.want) {
					t.Errorf("the check kills %v and says %q, %v, and want %v killed", killed, said, err, c.want)
				}
			})
		})
	}
}

// The check waits for the processes unread at its first look, and for no other: one that starts
// its exec at a later look, as some process of a busy machine always does, does not hold it. After
// a look that found a marked process it waits for each one unread, which that process may have
// started.
//
// What it costs when this fails: every run on a busy machine takes the whole grace to end, or a
// process a marked one started as it ended is missed.
func TestTheCheckWaitsOnlyForWhatItsFirstLookCouldNotRead(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name  string
		seen  []look
		looks int
	}{
		{"none unread", []look{{}}, 1},
		{"another each look", []look{{unread: []int{1001}}, {unread: []int{1002}}, {unread: []int{1003}}}, 2},
		{"one started by a marked one", []look{{found: []proc{{pid: 41}}}, {unread: []int{1002}}, {}}, 3},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				var n int
				if found, err := settled(looks(&n, c.seen...)); err != nil || len(found) != 0 || n != c.looks {
					t.Errorf("settled finds %v, %v, in %d looks, and want none in %d", found, err, n, c.looks)
				}
			})
		})
	}
}
