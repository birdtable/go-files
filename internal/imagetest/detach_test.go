package imagetest

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
)

// busy is a host whose image is held by the system's disk helpers until freeAt from the first
// try, as diskarbitrationd holds a volume just used: every way before then answers "Resource
// busy", and the first at or after it takes the image off. Each way takes takes, none unless set. Its volume is mounted on mnt until
// unmountAt, or never when that is 0, or from the start not at all when gone. Once a way takes the
// image off, its listing names the image for lag more, as hdiutil's can. Its clock moves only
// in its waits, so what it records is a count of work at times it set, never the machine's. Its
// listing names the image only from listedAt, as hdiutil's can miss one just attached, and before
// then names it with no disk when noDisk is set. Its listing names the image's helper as pid, none
// when 0, or fails with pidErr; the helper exits at exitAt, or never when stays is set, and a wait
// on it fails with exitErr. Each wait on a process records its pid and how long it may last.
// The run's diskimages-helpers that its listing names for no image are loose, each read counted in
// looseReads, or the read fails with looseErr; one of them that is not the image's helper exits at
// once, or never when looseStays is set.
// Its listing counts its looks, and the looks blind names, by their count from 1, name no image
// whatever is attached, as hdiutil's can miss one a moment after its attach, or after a way; every
// look from blindFrom on does, none when 0. A way is given the disk the last look named, or the test
// fails. The tries empty names, by their count from 1, pass and take nothing off.
// Its image comes off by itself at offBy, none when 0, as an eject that failed can land later;
// from then its disk is another image's, so the listing names it for that one, a way run on it
// passes and takes that image off, and each such way is recorded in strays.
// Its run is a hosted runner's when hosted is set, and root's lsof names holding, or fails with
// holdErr; each time it is asked is counted in holdAsks. Each line reported for the job log is kept in
// reported, unless reportErr fails it. Right after a try, root's lsof on the last listing's disks
// names atOnce, and says atOnceSaid, or fails with atOnceErr, each read counted in atOnceAsks; a
// look between the try and that read fails the test. That read takes readTakes, the one at the
// deadline holdTakes, and the red's own holdersTake, each timed in laps, as each look is.
type busy struct {
	atOnce      []Holder
	atOnceErr   error
	atOnceSaid  string
	atOnceAsks  int
	looksAtTry  int
	readTakes   time.Duration
	holdTakes   time.Duration
	holdersTake time.Duration

	hosted     bool
	holding    []Holder
	holdErr    error
	holdAsks   int
	reported   []string
	reportErr  error
	t          *testing.T
	start      time.Time
	clock      time.Time
	freeAt     time.Duration
	unmount    time.Duration
	gone       bool
	off        bool
	tries      []time.Duration
	waits      int
	holderOf   string
	asked      []string
	freeOn     int
	lag        time.Duration
	offAt      time.Duration
	waitErr    error
	takes      time.Duration
	listedAt   time.Duration
	blind      []int
	blindFrom  int
	named      string
	empty      []int
	looks      int
	noDisk     bool
	pid        int
	pidErr     error
	pidReads   int
	exitAt     time.Duration
	stays      bool
	exitErr    error
	exits      []string
	offBy      time.Duration
	strays     []string
	loose      []int
	looseErr   error
	looseStays bool
	looseReads int
}

// another says that the image came off by itself, as offBy says, and its disk is another image's.
func (b *busy) another() bool { return b.offBy > 0 && b.elapsed() >= b.offBy }

const (
	mnt  = "/test/ext"
	img  = "/test/ext.dmg"
	disk = "/dev/disk9"
	// runMark is the run's mark the fake host says, for an excused hold's line.
	runMark = "1800000000-77"
)

func newBusy(t *testing.T, freeAt time.Duration) *busy {
	t.Helper()
	start := time.Unix(1_800_000_000, 0)
	return &busy{t: t, start: start, clock: start, freeAt: freeAt, holderOf: "lsof +f -- " + mnt + ": mds_stores 99 holds it"}
}

func (b *busy) elapsed() time.Duration { return b.clock.Sub(b.start) }

func (b *busy) mountedNow() bool {
	return !b.off && !b.gone && (b.unmount == 0 || b.elapsed() < b.unmount)
}

// readAtOnce is root's lsof right after a try, which no look comes before.
func (b *busy) readAtOnce() ([]string, []Holder, string, error) {
	if b.atOnceAsks++; b.looks != b.looksAtTry {
		b.t.Errorf("root's lsof was asked %d looks after the try at %s, and want it asked before any", b.looks-b.looksAtTry, b.elapsed())
	}
	b.clock = b.clock.Add(b.readTakes)
	return []string{disk}, b.atOnce, b.atOnceSaid, b.atOnceErr
}

func (b *busy) host() host {
	l := &laps{now: func() time.Time { return b.clock }}
	return host{
		laps: l,
		atOnce: func() ([]string, []Holder, string, error) {
			defer l.lap("the read at once")()
			return b.readAtOnce()
		},
		run: func(way []string, d string) ([]byte, error) {
			if d != disk {
				b.t.Fatalf("a way was given %q, and want the image's own disk %s", d, disk)
			}
			if d != b.named {
				b.t.Errorf("a way ran on %s at %s, and the last look named %q", d, b.elapsed(), b.named)
			}
			if b.tries = append(b.tries, b.elapsed()); len(b.tries) > 100 {
				b.t.Fatalf("a hundred tries, and still trying: the deadline does not end them")
			}
			b.looksAtTry = b.looks
			defer func() { b.clock = b.clock.Add(b.takes) }()
			if b.another() {
				b.strays = append(b.strays, fmt.Sprintf("at %s: %s %s", b.elapsed(), strings.Join(way, " "), d))
				return nil, nil
			}
			if slices.Contains(b.empty, len(b.tries)) {
				return nil, nil
			}
			if b.elapsed() >= b.freeAt || len(b.tries) == b.freeOn {
				if !b.off {
					b.offAt = b.elapsed()
				}
				b.off = true
				return nil, nil
			}
			return []byte(way[0] + ": Resource busy"), errors.New("exit status 1")
		},
		disk: func() (named string, _ error) {
			defer l.lap("the listing")()
			defer func() { b.named = named }()
			if b.looks++; slices.Contains(b.blind, b.looks) || b.blindFrom > 0 && b.looks >= b.blindFrom {
				return "", nil
			}
			if b.another() {
				return "", nil
			}
			if b.elapsed() < b.listedAt {
				if b.noDisk {
					return "", fmt.Errorf("hdiutil info names the image %s attached: %w", img, errNoDisk)
				}
				return "", nil
			}
			if b.off && b.elapsed() >= b.offAt+b.lag {
				return "", nil
			}
			return disk, nil
		},
		mounted: func() ([]string, error) {
			if b.mountedNow() {
				return []string{mnt}, nil
			}
			return nil, nil
		},
		wait: func(until time.Time) (bool, error) {
			b.waits++
			if b.waitErr != nil {
				return false, b.waitErr
			}
			if at := b.start.Add(b.unmount); b.mountedNow() && b.unmount > 0 && at.Before(until) {
				b.clock = at
				return true, nil
			}
			b.clock = until
			return false, nil
		},
		now: func() time.Time { return b.clock },
		holders: func(d string) string {
			defer l.lap("the red's holders")()
			b.clock = b.clock.Add(b.holdersTake)
			b.asked = append(b.asked, d)
			return b.holderOf
		},
		helper: func() (int, error) {
			b.pidReads++
			return b.pid, b.pidErr
		},
		exited: func(pid int, until time.Time) (bool, error) {
			b.exits = append(b.exits, fmt.Sprintf("pid %d for %s", pid, until.Sub(b.clock)))
			if b.exitErr != nil {
				return false, b.exitErr
			}
			if pid != b.pid {
				if b.looseStays {
					b.clock = until
					return false, nil
				}
				return true, nil
			}
			if at := b.start.Add(b.exitAt); !b.stays && at.Before(until) {
				if at.After(b.clock) {
					b.clock = at
				}
				return true, nil
			}
			b.clock = until
			return false, nil
		},
		hosted: b.hosted,
		holding: func(d string) ([]Holder, error) {
			if d != disk {
				b.t.Fatalf("root's lsof was asked of %q, and want the image's own disk %s", d, disk)
			}
			defer l.lap("the deadline's read")()
			b.clock = b.clock.Add(b.holdTakes)
			b.holdAsks++
			return b.holding, b.holdErr
		},
		loose: func() ([]int, error) {
			b.looseReads++
			return slices.Clone(b.loose), b.looseErr
		},
		mark: func() string { return runMark },
		report: func(line string) error {
			if b.reportErr != nil {
				return b.reportErr
			}
			b.reported = append(b.reported, line)
			return nil
		},
	}
}

func seconds(s ...float64) []time.Duration {
	d := make([]time.Duration, len(s))
	for i, v := range s {
		d[i] = time.Duration(v * float64(time.Second))
	}
	return d
}

// A busy volume that frees itself before the deadline comes off with no red: Ejects' ways go in
// order with a wait of its gap between two, and once they are spent hdiutil's detach is tried again
// after each wait, so a volume held past the last way still comes off. The tries that failed are
// logged, not failed.
//
// What it costs when this fails: a volume the system's disk helpers hold for a few seconds fails
// trust's image tests for their cleanup, not for the rule they check, on a macOS run that then has
// to be retried and says nothing (go-files PR 52, run 46143820627, attempt 3).
func TestABusyVolumeThatFreesItselfWithinTheDeadlineComesOffWithNoRed(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		freeAt time.Duration
		tries  []time.Duration
		log    string
	}{
		{7 * time.Second, seconds(0, 3, 6, 9), "came off by /usr/bin/hdiutil detach -force after 3 tries failed"},
		{14 * time.Second, seconds(0, 3, 6, 9, 12, 15), "came off by /usr/bin/hdiutil detach -force after 5 tries failed"},
		{29 * time.Second, seconds(0, 3, 6, 9, 12, 15, 18, 21, 24, 27, 30), "came off by /usr/bin/hdiutil detach -force after 10 tries failed"},
	} {
		t.Run(c.freeAt.String(), func(t *testing.T) {
			t.Parallel()
			b := newBusy(t, c.freeAt)
			got := &said{TB: t}
			detach(got, b.host(), img, mnt, Ejects())
			if len(got.errs) != 0 {
				t.Errorf("a volume freed at %s failed the test: %q, and want it off with no red", c.freeAt, got.errs)
			}
			if !slices.Equal(b.tries, c.tries) {
				t.Errorf("the ways were tried at %v, and want %v", b.tries, c.tries)
			}
			if len(got.logs) != 1 || !strings.Contains(got.logs[0], c.log) {
				t.Errorf("the log is %q, and want one line that it %s", got.logs, c.log)
			}
		})
	}
}

// A way that takes seconds to fail spends none of the last way's tries: hdiutil's detach is tried
// as many times as fit in the deadline at the gap apart had each way taken no time, each after a
// wait of the gap, past the deadline too. So a Mac whose ways each take 10 s gives it 8 tries, as
// a fast Mac does, and a volume freed after the deadline but within them comes off with no red.
// One held past them is red, and the red says when each try began and how long it took.
//
// What it costs when this fails: on a loaded runner the first three ways spend the 30 s,
// the forced detach is tried once, and a volume the system holds a little longer fails the test for
// its cleanup, with no line that says where the time went (go-files' first release-tier run, at
// 246bccce, macos-latest: four tries in all).
func TestAWayThatTakesSecondsLeavesTheLastWayItsTries(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name   string
		freeAt time.Duration
		tries  []time.Duration
		log    string
		red    []string
	}{
		{"freed at 100s", 100 * time.Second, seconds(0, 13, 26, 36, 49, 62, 75, 88, 101), "came off by /usr/bin/hdiutil detach -force after 8 tries failed", nil},
		{"never freed", time.Hour, seconds(0, 13, 26, 36, 49, 62, 75, 88, 101, 114, 127), "", []string{
			img + " is still attached as " + disk + " 2m17s after it was first tried",
			"at 0s, took 10s: /usr/bin/hdiutil detach " + disk + ": exit status 1",
			"at 2m7s, took 10s: /usr/bin/hdiutil detach -force " + disk + ": exit status 1",
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			b := newBusy(t, c.freeAt)
			b.takes = 10 * time.Second
			got := &said{TB: t}
			detach(got, b.host(), img, mnt, Ejects())
			if !slices.Equal(b.tries, c.tries) {
				t.Errorf("ways that take 10s each were tried at %v, and want %v, hdiutil's detach 8 times", b.tries, c.tries)
			}
			if c.log != "" && (len(got.logs) != 1 || !strings.Contains(got.logs[0], c.log)) {
				t.Errorf("the log is %q, and want one line that it %s", got.logs, c.log)
			}
			if len(got.errs) != min(len(c.red), 1) {
				t.Fatalf("the test failed with %q, and want %d failures", got.errs, min(len(c.red), 1))
			}
			for _, part := range c.red {
				if !strings.Contains(got.errs[0], part) {
					t.Errorf("the red is %q, and want it to say %q", got.errs[0], part)
				}
			}
		})
	}
}

// A volume that never frees is red once the deadline has passed, and the red names the image's
// disk, every try, what is still mounted on or beneath its folder, and what holds it, asked of the
// image's disk. So is a disk held with nothing mounted from it, as a hosted Mac's system holds one
// now and then (go-files daily runs 49181867581 and 49419263104): the cleanup fails, naming the
// image and its holder, and is never a skip, which would read the same as a real fault.
//
// What it costs when this fails: an image left attached passes the test, and stays attached for
// days (go-files#41); or a red says only that it failed, and the run that showed what held the
// volume is gone before anyone reads it; or a disk the system holds passes unseen, and its holder
// is never named.
func TestAVolumeThatNeverFreesIsRedAtTheDeadlineWithItsHolderNamed(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name    string
		unmount time.Duration
		on      []string
	}{
		{"a volume still on its folder", 0, []string{mnt}},
		{"a disk held with nothing mounted", time.Second, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			b := newBusy(t, time.Hour)
			b.unmount = c.unmount
			got := &said{TB: t}
			detach(got, b.host(), img, mnt, Ejects())
			if want := seconds(0, 3, 6, 9, 12, 15, 18, 21, 24, 27, 30); c.unmount == 0 && !slices.Equal(b.tries, want) {
				t.Errorf("the ways were tried at %v, and want %v, the last at the deadline", b.tries, want)
			}
			if len(got.errs) != 1 {
				t.Fatalf("the test failed with %q, and want one failure", got.errs)
			}
			for _, part := range []string{
				"the image's cleanup, not the rule: " + img + " is still attached as " + disk + " 30s after",
				"/usr/bin/hdiutil detach -force " + disk + ": exit status 1: /usr/bin/hdiutil: Resource busy",
				fmt.Sprintf("mounted on or beneath %s: %q", mnt, c.on),
				b.holderOf,
			} {
				if !strings.Contains(got.errs[0], part) {
					t.Errorf("the red is %q, and want it to say %q", got.errs[0], part)
				}
			}
			if !slices.Contains(b.asked, disk) {
				t.Errorf("what holds it was asked of the disks %q, and want %s among them", b.asked, disk)
			}
			if c.unmount == 0 {
				if n := strings.Count(got.errs[0], "Resource busy"); n != 11 {
					t.Errorf("the red names %d tries, and want all 11", n)
				}
			}
		})
	}
}

// The wait between two ways ends as soon as the volume on the image's folder lets go, as getfsstat
// shows it, not at the gap's end: it waits on the condition, not for a fixed pause. Where nothing
// was mounted as it began, the disk alone is held, which the mount table does not show, and the
// wait lasts the gap.
//
// What it costs when this fails: each cleanup that waits sits out the whole gap after the volume
// is gone, and a red test's cleanup takes its full deadline; or a wait that ends on any change at
// all tries the next way into a volume still held, and the gap is spent in a row of busy tries.
func TestTheWaitBetweenTwoWaysEndsWhenTheVolumeLetsGo(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name          string
		unmount, free time.Duration
		gone          bool
		tries         []time.Duration
	}{
		{"unmounted at 1.5s", 1500 * time.Millisecond, 1500 * time.Millisecond, false, seconds(0, 1.5)},
		{"unmounted at 4s", 4 * time.Second, 4 * time.Second, false, seconds(0, 3, 4)},
		{"never mounted", 0, 4 * time.Second, true, seconds(0, 3, 6)},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			b := newBusy(t, c.free)
			b.unmount, b.gone = c.unmount, c.gone
			got := &said{TB: t}
			detach(got, b.host(), img, mnt, Ejects())
			if len(got.errs) != 0 || !slices.Equal(b.tries, c.tries) {
				t.Errorf("the ways were tried at %v, with the failures %q, and want them at %v with none", b.tries, got.errs, c.tries)
			}
		})
	}
}

// Every way is tried once however short the deadline, back to back when it has passed: a plan of
// no time is the ways with no wait, and the red still comes.
//
// What it costs when this fails: a deadline spent before the last way skips hdiutil's detach, the
// one way that takes a busy image off, and an image comes off red that the next try would have
// taken off.
func TestEveryWayIsTriedOnceHoweverShortTheDeadline(t *testing.T) {
	t.Parallel()
	b := newBusy(t, time.Hour)
	p := Ejects()
	p.Within = 0
	got := &said{TB: t}
	detach(got, b.host(), img, mnt, p)
	if !slices.Equal(b.tries, seconds(0, 0, 0, 0)) || b.waits != 0 || len(got.errs) != 1 {
		t.Errorf("tried at %v after %d waits, failing %q, and want each of the 4 ways once, with no wait, and one failure", b.tries, b.waits, got.errs)
	}
}

// A way that passes and leaves the image named by the listing is looked at again after a wait of at
// most the gap, however short the deadline, and an image off by then came off by that way: hdiutil's
// listing can name an image for a while after its own detach has printed it ejected and exited 0.
// Named still past the gap, the way counts as failed, and the next goes, so the wait is the gap's
// at most for each way that passes.
//
// What it costs when this fails: trust's eject test fails on a loaded Mac for its cleanup, though
// hdiutil printed the disk ejected and the image came off, and a push waits on a retry that says
// nothing (go-files main 1fb0aef, its pre-push tier); or a listing that never lets go holds each
// way that passes past the gap, and a red cleanup runs on past its deadline.
func TestAWayThatPassesIsLookedAtAgainWhileTheListingLags(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name   string
		freeOn int
		lag    time.Duration
		tries  []time.Duration
		waits  int
		log    string
		err    string
	}{
		{"the first way passes and is listed 1s more", 1, time.Second, seconds(0), 1, "", ""},
		{"hdiutil passes after 3 tries failed and is listed 1s more", 4, time.Second, seconds(0, 0, 0, 0), 1, "came off by /usr/bin/hdiutil detach -force after 3 tries failed", ""},
		{"the first way passes and is listed past the gap", 1, time.Hour, seconds(0, 3, 3, 3), 1, "", "/usr/bin/hdiutil detach " + disk + ": it passed, and the image is still attached"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			b := newBusy(t, time.Hour)
			b.freeOn, b.lag = c.freeOn, c.lag
			p := Ejects()
			p.Within = 0
			got := &said{TB: t}
			detach(got, b.host(), img, mnt, p)
			if !slices.Equal(b.tries, c.tries) || b.waits != c.waits {
				t.Errorf("tried at %v after %d waits, and want %v after %d", b.tries, b.waits, c.tries, c.waits)
			}
			if c.log == "" && len(got.logs) != 0 || c.log != "" && (len(got.logs) != 1 || !strings.Contains(got.logs[0], c.log)) {
				t.Errorf("the log is %q, and want %q", got.logs, c.log)
			}
			if c.err == "" && len(got.errs) != 0 || c.err != "" && (len(got.errs) != 1 || !strings.Contains(got.errs[0], c.err)) {
				t.Errorf("the test failed with %q, and want %q", got.errs, c.err)
			}
		})
	}
}

// An image the listing does not name yet, or names with no disk, while its volume is mounted on
// its folder, is looked for again after each wait of the gap, until the deadline, or a gap however
// short the deadline, and taken off once it is named. Still not named at the deadline with its
// volume mounted is red, and the red names the volume and what holds it. Not named, with nothing
// mounted, is an image not attached, left with no wait and no red; named with no disk, it is
// looked for till the deadline all the same, and red with that.
//
// What it costs when this fails: hdiutil's listing misses an image for a moment after the attach
// that put it on has returned, the cleanup takes the image as not attached and passes, and the
// image stays attached, its folder held: trust's TestAnImageIsDetachedHoweverItsTestEnds/panics
// red on macOS (go-files PR 101, run 46646289649), and the owners-off test's TempDir cleanup
// "resource busy" in a pre-push run.
// An image that comes off during the wait between two ways, as an eject that failed lands later,
// has no way run on the disk it had: the listing is read again before each way, names it no more,
// and so it came off, which is logged, not failed.
//
// What it costs when this fails: macOS hands the freed disk number to the next image attached, and
// the way run on the old number takes another test's image off, a forced detach unmounting its
// volume while it is used, and that test fails for a cleanup not its own (go-files daily run
// 49693680610, macos-latest: final_darwin_test.go:245 found its APFS image already off).
func TestAnImageThatComesOffDuringAWaitHasNoWayRunOnTheDiskItHad(t *testing.T) {
	t.Parallel()
	b := newBusy(t, time.Hour)
	b.gone, b.offBy = true, time.Second
	got := &said{TB: t}
	detach(got, b.host(), img, mnt, Ejects())
	if len(b.strays) != 0 {
		t.Errorf("a way ran on %s once the image had come off and the disk was another image's: %q, and want none", disk, b.strays)
	}
	if !slices.Equal(b.tries, seconds(0)) {
		t.Errorf("tried at %v, and want %v", b.tries, seconds(0))
	}
	if len(got.errs) != 0 || len(got.logs) != 1 || !strings.Contains(got.logs[0], img+" came off while it was waited for, after 1 tries failed") {
		t.Errorf("the test failed with %q and logged %q, and want no failure and one log that it came off while waited for", got.errs, got.logs)
	}
}

func TestAnImageTheListingDoesNotNameYetIsLookedForAgainWhileItsVolumeIsMounted(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name     string
		listedAt time.Duration
		noDisk   bool
		gone     bool
		within   time.Duration
		tries    []time.Duration
		waits    int
		red      []string
	}{
		{"named at 1s", time.Second, false, false, 30 * time.Second, seconds(3), 1, nil},
		{"named with no disk till 1s", time.Second, true, false, 30 * time.Second, seconds(3), 1, nil},
		{"named at 1s, a deadline of none", time.Second, false, false, 0, seconds(3), 1, nil},
		{"never named", time.Hour, false, false, 30 * time.Second, nil, 10, []string{
			img + ": the listing names no image from it, and " + fmt.Sprintf("%q", []string{mnt}) + " is mounted on or beneath " + mnt,
			"mds_stores 99 holds it",
		}},
		{"never named, nothing mounted", time.Hour, false, true, 30 * time.Second, nil, 0, nil},
		{"named with no disk, nothing mounted", time.Hour, true, true, 30 * time.Second, nil, 10, []string{img + ": hdiutil info names the image " + img + " attached: it is listed with no disk yet"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			b := newBusy(t, 0)
			b.listedAt, b.noDisk, b.gone = c.listedAt, c.noDisk, c.gone
			p := Ejects()
			p.Within = c.within
			got := &said{TB: t}
			detach(got, b.host(), img, mnt, p)
			if !slices.Equal(b.tries, c.tries) || b.waits != c.waits {
				t.Errorf("tried at %v after %d waits, and want %v after %d", b.tries, b.waits, c.tries, c.waits)
			}
			if len(got.errs) != min(len(c.red), 1) {
				t.Fatalf("the test failed with %q, and want %d failures", got.errs, min(len(c.red), 1))
			}
			for _, part := range c.red {
				if !strings.Contains(got.errs[0], part) {
					t.Errorf("the red is %q, and want it to say %q", got.errs[0], part)
				}
			}
		})
	}
}

// An image a look at the listing misses is not off while its volume is mounted on its folder,
// whichever look misses it: the one after a way that failed, after one that passed, or the one before
// a way. It is looked for again after a wait on the mount table, and the next way takes it off. One
// the listing names no more, its volume mounted to the end, is red: the red names the volume and the
// tries that failed, and no way runs on the disk an earlier look named. Where no wait can be made, it
// is red with no look again.
//
// What it costs when this fails: a cleanup says the image came off, and leaves it attached, its
// folder held, for days; and trust's eject test is red now and then for the listing, not for the
// cleanup (go-files run 50963638497, macos-latest: "came off by /usr/bin/false after 2 tries
// failed", with /dev/disk7 listed and its volume mounted right after).
func TestAnImageALookMissesIsNotOffWhileItsVolumeIsMounted(t *testing.T) {
	t.Parallel()
	unnamed := img + ": the listing names no image from it, and " + fmt.Sprintf("%q", []string{mnt}) + " is mounted on or beneath " + mnt
	for _, c := range []struct {
		name  string
		set   func(b *busy)
		tries []time.Duration
		log   string
		reds  []string
	}{
		{"after a way that failed", func(b *busy) { b.blind, b.freeOn = []int{2}, 2 }, seconds(0, 6), "came off by /usr/bin/hdiutil detach after 1 tries failed", nil},
		{"after a way that passed", func(b *busy) { b.blind, b.freeOn, b.empty = []int{2}, 2, []int{1} }, seconds(0, 9), "came off by /usr/bin/hdiutil detach after 1 tries failed", nil},
		{"before a way", func(b *busy) { b.blind, b.freeOn = []int{3}, 2 }, seconds(0, 6), "came off by /usr/bin/hdiutil detach after 1 tries failed", nil},
		{"every look after a way", func(b *busy) { b.blindFrom = 2 }, seconds(0), "", []string{unnamed}},
		{"every look from the one before a way", func(b *busy) { b.blindFrom = 3 }, seconds(0), "", []string{unnamed}},
		{"before a way, and no wait can be made", func(b *busy) { b.blind, b.waitErr = []int{3}, errors.New("kqueue: no") }, seconds(0), "", []string{"the wait between two ways failed", unnamed}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			b := newBusy(t, time.Hour)
			c.set(b)
			got := &said{TB: t}
			detach(got, b.host(), img, mnt, Ejects())
			if !slices.Equal(b.tries, c.tries) {
				t.Errorf("tried at %v, and want %v", b.tries, c.tries)
			}
			if c.log == "" && len(got.logs) != 0 || c.log != "" && (len(got.logs) != 1 || !strings.Contains(got.logs[0], c.log)) {
				t.Errorf("the log is %q, and want %q", got.logs, c.log)
			}
			if len(got.errs) != len(c.reds) {
				t.Fatalf("the test failed with %q, and want %d failures, saying %q", got.errs, len(c.reds), c.reds)
			}
			for i, part := range c.reds {
				if !strings.Contains(got.errs[i], part) {
					t.Errorf("failure %d is %q, and want it to say %q", i, got.errs[i], part)
				}
			}
			if n := len(got.errs); n > 0 && (!strings.Contains(got.errs[n-1], "at 0s, took 0s: /usr/bin/hdiutil detach "+disk) || !strings.Contains(got.errs[n-1], b.holderOf)) {
				t.Errorf("the red is %q, and want it to name the try that failed and what holds the volume", got.errs[n-1])
			}
		})
	}
}

// said is a test's TB that keeps what detach logs and fails instead of saying it.
type said struct {
	testing.TB
	logs, errs []string
}

func (s *said) Logf(format string, args ...any) {
	s.logs = append(s.logs, fmt.Sprintf(format, args...))
}
func (s *said) Errorf(format string, args ...any) {
	s.errs = append(s.errs, fmt.Sprintf(format, args...))
}

// A wait that fails is no reason to leave hdiutil's detach untried: each way left is tried once,
// back to back, and the test is red with the wait's error, whether the image came off or not.
//
// What it costs when this fails: a Mac that will not watch its mount table stops the cleanup after
// diskutil's first try, and leaves attached an image hdiutil's detach would have taken off; or a
// cleanup with no wait between its ways passes, and nobody learns the wait is gone.
func TestAWaitThatFailsLeavesEveryWayTriedOnceAndTheTestRed(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name   string
		freeOn int
		errs   []string
		logs   int
	}{
		{"never off", 0, []string{"the wait between two ways failed, so each way was tried once with none: kqueue: no", img + " is still attached as " + disk}, 0},
		{"off by hdiutil", 4, []string{"the wait between two ways failed, so each way was tried once with none: kqueue: no"}, 1},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			b := newBusy(t, time.Hour)
			b.freeOn, b.waitErr = c.freeOn, errors.New("kqueue: no")
			got := &said{TB: t}
			detach(got, b.host(), img, mnt, Ejects())
			if !slices.Equal(b.tries, seconds(0, 0, 0, 0)) || b.waits != 1 || len(got.logs) != c.logs {
				t.Errorf("tried at %v after %d waits, logging %q, and want each of the 4 ways once after the one wait that failed, with %d logs", b.tries, b.waits, got.logs, c.logs)
			}
			if len(got.errs) != len(c.errs) {
				t.Fatalf("the test failed with %q, and want %d failures", got.errs, len(c.errs))
			}
			for i, want := range c.errs {
				if !strings.Contains(got.errs[i], want) {
					t.Errorf("failure %d is %q, and want it to say %q", i, got.errs[i], want)
				}
			}
		})
	}
}

// An image that comes off has its helper waited for, the process its listing named before the
// first way ran, for Ejects' 30 s at most: one that exits then ends the wait with no line, one
// still running at its end is logged, not failed, as whether it outlives the tests is the run's
// check to say, and a wait that fails is red. An image that does not come off, a listing that
// names no helper, and a plan with no Helper wait have none waited for, and the last no helper
// read; a helper that cannot be read is red. Each diskimages-helper of the run's that the listing
// names for no image, as a make's own attach starts, is waited for too, within the same 30 s, once
// the image is off, the image's own helper once; one still running is logged, and a read of them
// that fails is red, the image's helper still waited for. None are read where the image does not
// come off, or the plan has no Helper wait.
//
// What it costs when this fails: hdiutil attach's diskimages-helper, which carries the test's
// environment, is still running for a second or two after its image comes off, so the confine
// test binary's childtest check ends it and fails a run whose every test passed (go-files PR 126,
// run 46998116665, macos-latest: pid 4182); and hdiutil create -fs's own helper, which the image's
// listing never names, was ended so in trust (go-files#205's run 49802205425, attempt 1: pid 9661).
func TestAnImageThatComesOffHasItsHelperWaitedFor(t *testing.T) {
	t.Parallel()
	const pid = 4182
	for _, c := range []struct {
		name  string
		set   func(b *busy)
		plan  func(p Plan) Plan
		reads int
		looks int
		exits []string
		logs  []string
		errs  []string
	}{
		{"exits", func(b *busy) { b.exitAt = 12 * time.Second }, nil, 1, 1, []string{"pid 4182 for 30s"}, []string{"came off by /usr/bin/hdiutil detach -force after 3 tries failed"}, nil},
		{"exits before the wait", func(b *busy) { b.exitAt = time.Second }, nil, 1, 1, []string{"pid 4182 for 30s"}, []string{"came off by"}, nil},
		{"stays", func(b *busy) { b.stays = true }, nil, 1, 1, []string{"pid 4182 for 30s"}, []string{"came off by", img + " came off, and its helper, pid 4182, was still running 30s after"}, nil},
		{"wait fails", func(b *busy) { b.exitErr = errors.New("kevent: no") }, nil, 1, 1, []string{"pid 4182 for 30s"}, []string{"came off by"}, []string{img + " came off, and the wait for its helper, pid 4182, to exit failed: kevent: no"}},
		{"never off", func(b *busy) { b.freeAt = time.Hour }, nil, 1, 0, nil, nil, []string{img + " is still attached as " + disk}},
		{"none named", func(b *busy) { b.pid = 0 }, nil, 1, 1, nil, []string{"came off by"}, nil},
		{"unreadable", func(b *busy) { b.pid, b.pidErr = 0, errors.New("hdid-pid \"x\"") }, nil, 1, 1, nil, []string{"came off by"}, []string{img + ": reading its helper's process: hdid-pid \"x\""}},
		{"no Helper wait", nil, func(p Plan) Plan { p.Helper = 0; return p }, 0, 0, nil, []string{"came off by"}, nil},
		{"a make's helper exits", func(b *busy) { b.loose = []int{pid, 5150} }, nil, 1, 1, []string{"pid 4182 for 30s", "pid 5150 for 30s"}, []string{"came off by"}, nil},
		{"a make's helper stays", func(b *busy) { b.loose, b.looseStays = []int{5150, pid}, true }, nil, 1, 1, []string{"pid 4182 for 30s", "pid 5150 for 30s"}, []string{"came off by", img + " came off, and a diskimages-helper of the run's that the listing names for no image, pid 5150, was still running 30s after"}, nil},
		{"the run's helpers unreadable", func(b *busy) { b.loose, b.looseErr = []int{5150}, errors.New("kern.procargs2: no") }, nil, 1, 1, []string{"pid 4182 for 30s"}, []string{"came off by"}, []string{img + " came off, and the run's diskimages-helpers the listing names for no image could not be read: kern.procargs2: no"}},
		{"a make's helper, none named", func(b *busy) { b.pid, b.loose = 0, []int{5150} }, nil, 1, 1, []string{"pid 5150 for 30s"}, []string{"came off by"}, nil},
		{"never on", func(b *busy) { b.off, b.loose = true, []int{5150} }, nil, 0, 0, nil, nil, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			b := newBusy(t, 7*time.Second)
			b.pid = pid
			if c.set != nil {
				c.set(b)
			}
			p := Ejects()
			if c.plan != nil {
				p = c.plan(p)
			}
			got := &said{TB: t}
			detach(got, b.host(), img, mnt, p)
			if b.pidReads != c.reads || b.looseReads != c.looks || !slices.Equal(b.exits, c.exits) {
				t.Errorf("the helper was read %d times, the run's loose helpers %d, and they were waited for as %q, and want %d, %d and %q", b.pidReads, b.looseReads, b.exits, c.reads, c.looks, c.exits)
			}
			for _, want := range []struct {
				kind      string
				got, want []string
			}{{"log", got.logs, c.logs}, {"red", got.errs, c.errs}} {
				if len(want.got) != len(want.want) {
					t.Errorf("the %ss are %q, and want %d, saying %q", want.kind, want.got, len(want.want), want.want)
					continue
				}
				for i, part := range want.want {
					if !strings.Contains(want.got[i], part) {
						t.Errorf("%s %d is %q, and want it to say %q", want.kind, i, want.got[i], part)
					}
				}
			}
		})
	}
}
