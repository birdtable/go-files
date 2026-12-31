package imagetest

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"
)

// On a hosted runner each try that failed says whom root's lsof named right after it, asked before
// any look at the listing (busy's atOnce sees to that), and no read of it decides: a hold is excused
// or red by the read at the deadline alone, whatever these named, and the tries are the same. A try
// that passed is not asked about, and off a hosted runner none is.
//
// What it costs when this fails: a hold that ends before the deadline's read is red with nobody
// named, and the run that showed its holder is gone (go-files' release tier run 53018524280); or
// the read excuses a hold the deadline's read would not, and an image left attached passes; or a
// read that could not look says nobody held the disk.
func TestEachFailedTrySaysWhomRootsLsofNamedRightAfterItAndThatDecidesNothing(t *testing.T) {
	t.Parallel()
	alone, mds := []Holder{storagekitd()}, []Holder{{Command: "mds", PID: 99}}
	for _, c := range []struct {
		name            string
		hosted          bool
		atOnce, holding []Holder
		atOnceErr       error
		atOnceSaid      string
		empty           []int
		says, red       string
	}{
		{name: "storagekitd at the try, nobody at the deadline", hosted: true, atOnce: alone, says: "named [{Command:storagekitd PID:260 UID:0}]", red: "root's lsof names no process"},
		{name: "nobody at the try, storagekitd at the deadline", hosted: true, holding: alone, says: "named nobody"},
		{name: "another at the try, storagekitd at the deadline", hosted: true, atOnce: mds, holding: alone, says: "named [{Command:mds PID:99 UID:0}]"},
		{name: "a read that fails, storagekitd at the deadline", hosted: true, atOnceErr: errors.New("sudo -n lsof: signal: killed"), holding: alone, says: "failed: sudo -n lsof: signal: killed"},
		{name: "a read that could not look, nobody at the deadline", hosted: true, atOnceSaid: "lsof: status error on /dev/disk9", says: `named nobody, and said "lsof: status error on /dev/disk9"`, red: "root's lsof names no process"},
		{name: "a first try that passed", hosted: true, holding: alone, empty: []int{1}, says: "named nobody"},
		{name: "a developer's Mac", atOnce: alone, holding: alone, red: "GITHUB_ACTIONS is not true"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			b, plain := newBusy(t, time.Hour), newBusy(t, time.Hour)
			b.hosted, b.atOnce, b.atOnceErr, b.atOnceSaid, b.holding = c.hosted, c.atOnce, c.atOnceErr, c.atOnceSaid, c.holding
			for _, h := range []*busy{b, plain} {
				h.unmount, h.empty = time.Second, c.empty
			}
			got := &said{TB: t}
			detach(got, b.host(), ownImage(t), mnt, Ejects())
			detach(&said{TB: t}, plain.host(), ownImage(t), mnt, Ejects())
			if !slices.Equal(b.tries, plain.tries) {
				t.Errorf("the ways were tried at %v, and want them tried as with no read, at %v", b.tries, plain.tries)
			}
			if (len(got.errs) != 0) != (c.red != "") || c.red != "" && !strings.Contains(got.errs[0], c.red) {
				t.Errorf("the test failed with %q, and want it red by the deadline's read alone: %q", got.errs, c.red)
			}
			asks := 0
			if c.hosted {
				asks = len(b.tries) - len(c.empty)
			}
			text := strings.Join(append(got.logs, got.errs...), "\n")
			if all, right := strings.Count(text, "right after it"), strings.Count(text, "; right after it, root's lsof on "+disk+", in 0s, "+c.says); b.atOnceAsks != asks || all != asks || right != asks {
				t.Errorf("root's lsof was asked %d times, and %d tries say so, %d of them that it %s, and want %d of each:\n%s", b.atOnceAsks, all, right, c.says, asks, text)
			}
		})
	}
}

// A red says when each command since the last try ended began, and how long it took, the red's own
// among them, and no command before that end. One with no try, the first look having failed, has
// no such line.
//
// What it costs when this fails: a red whose reads came minutes after the last try says nobody held
// the disk, and nobody can see that the hold had time to end, or which command took that time.
func TestARedSaysWhatEachCommandSinceTheLastTryTook(t *testing.T) {
	t.Parallel()
	b := newBusy(t, time.Hour)
	b.unmount, b.hosted = time.Second, true
	b.takes, b.readTakes, b.holdTakes, b.holdersTake = 5*time.Second, time.Second, 36*time.Second, 2*time.Second
	got := &said{TB: t}
	detach(got, b.host(), ownImage(t), mnt, Ejects())
	want := strings.Join([]string{
		"",
		"the last try ended 39s before this; each command since, by when it began after that end:",
		"at 0s, took 1s: the read at once",
		"at 1s, took 0s: the listing",
		"at 1s, took 36s: the deadline's read",
		"at 37s, took 2s: the red's holders",
	}, "\n")
	if len(got.errs) != 1 || !strings.HasSuffix(got.errs[0], want) {
		t.Errorf("the red is %q, and want it to end %q", got.errs, want)
	}
	for _, c := range []struct {
		name      string
		blindFrom int
		want      bool
	}{{"a look after a try", 2, true}, {"the first look", 1, false}} {
		b := newBusy(t, time.Hour)
		b.blindFrom = c.blindFrom
		got := &said{TB: t}
		detach(got, b.host(), ownImage(t), mnt, Ejects())
		if len(got.errs) != 1 || strings.Contains(got.errs[0], "\nthe last try ended ") != c.want {
			t.Errorf("%s fails: the red is %q, and want one that says when the last try ended: %t", c.name, got.errs, c.want)
		}
	}
}
