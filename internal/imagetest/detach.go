package imagetest

import (
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"
)

// Plan is how a detach takes an image off: the ways it tries, in order, each a program by its full
// path and its arguments, given the image's own disk last; the deadline from its start, Within;
// and the most one wait between two ways lasts, Gap, which is also the most a way that passed waits
// for the listing to let the image go. Every way is tried once, however short Within is; after the
// last, it is tried again after each wait, until Within has passed and it has been tried as many
// times as lastTries says. Helper is the most it waits, once the image is off, for the image's own
// helper process to exit, as helperGone says; none is no wait, and no look for one.
type Plan struct {
	Ways   [][]string
	Within time.Duration
	Gap    time.Duration
	Helper time.Duration
}

// Ejects is the plan every image's cleanup takes: diskutil's forced eject, three times, as it fails
// once in a while on a busy Mac ("Resource busy") and passes on the next try, and last hdiutil's
// forced detach, which goes to the image's device by another road and takes it off even when busy,
// tried again until 30 s have passed, and 8 times at least, as many as fit in 30 s had each way
// taken no time. diskarbitrationd and the system's own disk helpers hold a volume just used for a
// short while (go-files#55), so a wait between two ways, of 3 s at most, lets them go first. On a
// hosted macOS runner they hold an image for longer, and each way can take seconds to fail, so the
// count, not the 30 s, is what leaves hdiutil's detach its tries there. Once the image is off its
// diskimages-helper, which hdiutil attach started with the test's environment, is waited for, 30 s
// at most: it outlives the detach that took its image off for a while, and a test binary whose
// TestMain is childtest.Main ends it, red, when it is still there as the tests end (go-files PR
// 126, run 46998116665, macos-latest).
func Ejects() Plan {
	return Plan{
		Ways: [][]string{
			{"/usr/sbin/diskutil", "eject", "force"},
			{"/usr/sbin/diskutil", "eject", "force"},
			{"/usr/sbin/diskutil", "eject", "force"},
			{"/usr/bin/hdiutil", "detach", "-force"},
		},
		Within: 30 * time.Second,
		Gap:    3 * time.Second,
		Helper: 30 * time.Second,
	}
}

// host is what a detach asks the system: run a way on the image's disk; the image's own disk, or
// "" when it is off; every mount point on or beneath the image's folder; wait until the mount
// table may have changed, or until a time, whichever comes first, and say which; the time; what
// holds the image, by its folder and by its disk, for a red, and whether nothing of the test's
// holds it; the process id of the image's helper, as the listing names it, or 0 where it names
// none; and wait until a process has exited, or until a time, whichever comes first, and say
// which. The system's is in the files of each system.
type host struct {
	run     func(way []string, disk string) ([]byte, error)
	disk    func() (string, error)
	mounted func() ([]string, error)
	wait    func(until time.Time) (changed bool, err error)
	now     func() time.Time
	holders func(disk string) (string, bool)
	helper  func() (int, error)
	exited  func(pid int, until time.Time) (bool, error)
}

// detach takes the image at img off by the first of p's ways that does, as Plan says. A way that
// passes and leaves the image listed is looked at again, as looked says, and still listed (an
// eject that unmounted the volume and kept the disk) counts as failed. Between two ways it waits,
// as settle says, never past the deadline, but for a try of the last way owed past it, as
// lastTries says, which waits the gap. Tries that failed before the image came off are logged, not
// failed: the rule was judged before the cleanup, and a cleanup that got there is not the rule's
// result. When the image is still attached once the deadline has passed and the last way has had
// its tries, the test fails, says it is the image's cleanup, not the rule, names every try with
// when it began and how long it took, and names what is mounted on or beneath mnt and what holds
// it. Where what holds it is nothing of the test's (h.holders says: nothing is mounted from its
// disk, here or anywhere, and no process of this account has the disk open), the test does not
// fail: detach answers that red, held, and its caller says what comes of it, as Detach and cleared
// do. A wait that fails (the mount table cannot be read or watched) is not a cleanup that got
// there: the ways left are each tried once with no wait, so hdiutil's detach still runs, and the
// test fails with the wait's error, the image off or not. An image the listing does not name is
// looked for again, as listed says, and one not attached, with nothing mounted on or beneath mnt,
// is left as it is. Where p has a Helper wait, the image's helper is read from the listing once
// the image is found attached, before any way runs, as the listing no longer names it once the
// image is off; one that cannot be read fails the test. An image that came off has its helper
// waited for, as helperGone says.
func detach(t testing.TB, h host, img, mnt string, p Plan) (red string) {
	t.Helper()
	first := h.now()
	s := schedule{p: p, until: first.Add(p.Within), last: lastTries(p)}
	disk, err := h.disk()
	disk, err = listed(h, mnt, disk, err, s.until, p.Gap)
	pid := helperOf(t, h, img, disk, err, p)
	var failed []string
	var waitErr error
	for i := 0; err == nil && disk != "" && len(p.Ways) > 0; i++ {
		if i >= len(p.Ways) && waitErr != nil || s.done(i, h.now()) {
			break
		}
		if i > 0 && waitErr == nil {
			waitErr = settle(h, s.by(i, h.now()), p.Gap)
		}
		way := p.Ways[min(i, len(p.Ways)-1)]
		began := h.now()
		out, runErr := h.run(way, disk)
		took := h.now().Sub(began)
		was := disk
		if disk, err, waitErr = looked(h, runErr == nil, waitErr, p.Gap); err == nil && disk == "" {
			if len(failed) > 0 {
				t.Logf("the image's cleanup, not the rule: %s came off by %s after %d tries failed:\n%s", img, strings.Join(way, " "), len(failed), strings.Join(failed, "\n"))
			}
			break
		}
		if runErr == nil {
			runErr = errors.New("it passed, and the image is still attached")
		}
		failed = append(failed, fmt.Sprintf("at %s, took %s: %s %s: %v: %s", began.Sub(first).Round(time.Millisecond), took.Round(time.Millisecond), strings.Join(way, " "), was, runErr, strings.TrimSpace(string(out))))
	}
	if waitErr != nil {
		t.Errorf("the image's cleanup, not the rule: %s: the wait between two ways failed, so each way was tried once with none: %v", img, waitErr)
	}
	switch {
	case err != nil:
		t.Errorf("the image's cleanup, not the rule: %s: %v; tries that failed:\n%s", img, err, strings.Join(failed, "\n"))
	case disk != "":
		return stuck(t, h, mnt, disk, fmt.Sprintf("the image's cleanup, not the rule: %s is still attached as %s %s after it was first tried, and every way to take it off failed:\n%s",
			img, disk, h.now().Sub(first).Round(time.Millisecond), strings.Join(failed, "\n")))
	default:
		helperGone(t, h, img, pid, p.Helper)
	}
	return ""
}

// stuck is detach's red for an image still attached as disk at the deadline, on mnt: tried, which
// names it and every try, then what is mounted on or beneath mnt and what holds the image. The
// test fails with it, or, where nothing is mounted there and h.holders says nothing of the test's
// holds the disk, it is answered.
func stuck(t testing.TB, h host, mnt, disk, tried string) string {
	t.Helper()
	on, merr := h.mounted()
	what, outside := h.holders(disk)
	red := fmt.Sprintf("%s\nmounted on or beneath %s: %q (%v); what holds it:\n%s", tried, mnt, on, merr, what)
	if outside && merr == nil && len(on) == 0 {
		return red
	}
	t.Errorf("%s", red)
	return ""
}

// held is each image a Detach left attached and skipped its test for, by its path, as Held says.
var held sync.Map //nolint:gochecknoglobals // Detach runs in a test's cleanup, and a check after that test reads Held; the test binary has nowhere else to say it

// Held says whether a Detach in this run left the image at img attached, held by nothing of the
// test's, and skipped its test for it, as detached says. A check that runs after that test, that
// the image is off, takes such an image as the skip has said it, not as a red of its own.
func Held(img string) bool {
	_, ok := held.Load(img)
	return ok
}

// detached is Detach on the host h: the image comes off by p, as detach says, and where it is
// still attached at p's deadline, held by nothing of the test's (a disk the system holds with
// nothing mounted from it, as macOS 26 does on a hosted Intel runner now and then, every way busy
// for minutes, go-files daily runs 49181867581 and 49419263104), the test is skipped, not failed,
// with detach's red and why, and Held names the image from then on. The rule was judged before
// the cleanup; a red here would be the runner's, which no change to go-files turns green, and a
// longer wait only hides it for longer. A test that failed already stays failed.
func detached(t testing.TB, h host, img, mnt string, p Plan) {
	t.Helper()
	if red := detach(t, h, img, mnt, p); red != "" {
		held.Store(img, struct{}{})
		t.Skipf("%s\nnothing of the test's holds it, so the test skips, and does not fail: its rule was judged before this cleanup, and the system's hold on the disk is not the test's; the image stays attached until the system lets it go, and then comes off by hdiutil detach -force on its disk", red)
	}
}

// failHeld fails t with red, detach's answer for an image held by nothing of the test's, where
// there is one: an image a cleanup takes off mid-test, as cleared does between two makes, is
// still the test's to fail, as its rule is not yet judged.
func failHeld(t testing.TB, red string) {
	t.Helper()
	if red != "" {
		t.Errorf("%s", red)
	}
}

// holding is what holds the image's folder, for a red, as h.holders says it with no disk to name.
func holding(h host) string {
	what, _ := h.holders("")
	return what
}

// cleared takes the image at img off by p, as detach does, and answers once the listing names no
// disk from img, so a make run next never runs over it. detach takes an image the listing does not
// name, with nothing mounted on or beneath mnt, as not attached (listed), and an image the listing
// stops naming after a way as off (looked); hdiutil's listing can miss an image a moment after the
// attach that put it on has returned, and hdiutil create's own attach mounts nothing, so its
// half-made image can be taken as off while it is still attached (go-files run 47579315121,
// macos-latest: the next make found it attached). So it looks again after detach, and while the
// listing still names the image it waits on the mount table, p's Gap at most, and takes it off by
// p again, until p's Within has passed from its start: the bound of detach, not one of its own.
// The image still named then is its error, which says so; a look or a wait that fails is its error
// too. A detach that fails is t's Errorf, as detach says.
func cleared(t testing.TB, h host, img, mnt string, p Plan) error {
	t.Helper()
	first := h.now()
	until := first.Add(p.Within)
	failHeld(t, detach(t, h, img, mnt, p))
	for {
		disk, err := h.disk()
		switch {
		case err == nil && disk == "":
			return nil
		case err != nil && !errors.Is(err, errNoDisk):
			return err
		case !h.now().Before(until) && err != nil:
			return fmt.Errorf("%s is not off %s after its detach began: %w", img, h.now().Sub(first).Round(time.Millisecond), err)
		case !h.now().Before(until):
			return fmt.Errorf("%s is still attached as %s %s after its detach began", img, disk, h.now().Sub(first).Round(time.Millisecond))
		}
		end := h.now().Add(p.Gap)
		if p.Gap <= 0 || until.Before(end) {
			end = until
		}
		if _, werr := h.wait(end); werr != nil {
			return werr
		}
		if left := until.Sub(h.now()); left > 0 {
			again := p
			again.Within = left
			failHeld(t, detach(t, h, img, mnt, again))
		}
	}
}

// helperOf is the process id of the image img's helper, as the listing names it, where the image
// is attached, as disk and err, the listing's first answer, say, and p has a Helper wait; and 0
// where not, or where the listing names none. One that cannot be read is 0, and fails the test.
func helperOf(t testing.TB, h host, img, disk string, err error, p Plan) int {
	t.Helper()
	if err != nil || disk == "" || p.Helper <= 0 {
		return 0
	}
	pid, perr := h.helper()
	if perr != nil {
		t.Errorf("the image's cleanup, not the rule: %s: reading its helper's process: %v", img, perr)
		return 0
	}
	return pid
}

// helperGone waits, once the image img is off, for its helper, the process pid, to exit, until
// bound has passed from the wait's start; where pid is 0 there is none, and no wait. One still
// running then is logged, not failed: whether it outlives the tests is the run's check to say,
// childtest's where the package's TestMain is childtest.Main. A wait that fails fails the test.
func helperGone(t testing.TB, h host, img string, pid int, bound time.Duration) {
	t.Helper()
	if pid == 0 {
		return
	}
	began := h.now()
	gone, err := h.exited(pid, began.Add(bound))
	switch {
	case err != nil:
		t.Errorf("the image's cleanup, not the rule: %s came off, and the wait for its helper, pid %d, to exit failed: %v", img, pid, err)
	case !gone:
		t.Logf("the image's cleanup: %s came off, and its helper, pid %d, was still running %s after", img, pid, h.now().Sub(began).Round(time.Millisecond))
	}
}

// errNoDisk is a look at the listing that names the image with no disk yet, as hdiutil's can while
// an attach is still putting the image on.
var errNoDisk = errors.New("it is listed with no disk yet")

// listed is the image's disk after detach's first look, disk and err, named none, as hdiutil's
// listing can miss an image for a while after the attach that put it on has returned, as it can
// name one for a while after its detach (looked). While a volume is mounted on or beneath mnt, or
// the listing names the image with no disk, it looks again after each wait on the mount table, of
// the gap at most, until the listing names the image's disk, or the later of the deadline, until,
// and a gap from its start has passed. Nothing mounted there, and the image not listed, is an
// image not attached: "". A volume still mounted there, and the image still not listed, is an
// error that names the volume, so a cleanup never passes while a volume stays on the test's
// folder. A look or a wait that fails is its error.
func listed(h host, mnt, disk string, err error, until time.Time, gap time.Duration) (string, error) {
	if end := h.now().Add(gap); until.Before(end) {
		until = end
	}
	for disk == "" && (err == nil || errors.Is(err, errNoDisk)) {
		on, merr := h.mounted()
		switch {
		case merr != nil:
			return "", merr
		case len(on) == 0 && err == nil:
			return "", nil
		case !h.now().Before(until) && err != nil:
			return "", err
		case !h.now().Before(until):
			return "", fmt.Errorf("the listing names no image from it, and %q is mounted on or beneath %s; what holds it:\n%s", on, mnt, holding(h))
		}
		end := h.now().Add(gap)
		if until.Before(end) {
			end = until
		}
		if _, werr := h.wait(end); werr != nil {
			return "", werr
		}
		disk, err = h.disk()
	}
	return disk, err
}

// schedule is when detach tries p's ways: the deadline, until, and how many tries of the last way
// it makes at least, last.
type schedule struct {
	p     Plan
	until time.Time
	last  int
}

// done says that try i is not made: every way has had a try, the deadline has passed, and the
// last way has had its tries.
func (s schedule) done(i int, now time.Time) bool {
	n := len(s.p.Ways)
	return i >= n && !now.Before(s.until) && i-n+1 >= s.last
}

// by is when the wait before try i ends at the latest: the deadline, or the gap from now for a try
// of the last way owed past it.
func (s schedule) by(i int, now time.Time) time.Time {
	if i >= len(s.p.Ways) && !now.Before(s.until) {
		return now.Add(s.p.Gap)
	}
	return s.until
}

// lastTries is how many times detach tries p's last way at least: as many as fit in Within, Gap
// apart, after one try of each way before it, had every way taken no time. So a Mac whose ways
// each take seconds to fail still tries the last way that often, and the deadline is a count of
// tries, not the machine's speed. It is one when Within or Gap is none.
func lastTries(p Plan) int {
	if p.Within <= 0 || p.Gap <= 0 {
		return 1
	}
	return max(1, int((p.Within-time.Duration(len(p.Ways)-1)*p.Gap)/p.Gap)+1)
}

// looked is the image's disk after a way, or "" when it is off. When the way passed, no wait has
// failed (waitErr nil), and the image is still listed, it looks again after each wait on the mount
// table until the image is off or gap has passed, however near the deadline: hdiutil's listing can
// name an image for a while after its own detach printed it ejected and exited 0. It answers the
// disk last looked at, and waitErr, or the error of a wait of its own that failed.
func looked(h host, passed bool, waitErr error, gap time.Duration) (disk string, err, _ error) {
	if disk, err = h.disk(); err != nil || disk == "" || !passed || waitErr != nil {
		return disk, err, waitErr
	}
	end := h.now().Add(gap)
	for h.now().Before(end) {
		if _, waitErr = h.wait(end); waitErr != nil {
			return disk, nil, waitErr
		}
		if disk, err = h.disk(); err != nil || disk == "" {
			return disk, err, nil
		}
	}
	return disk, nil, nil
}

// settle is the wait between two ways, which ends on the first of three: nothing is mounted on or
// beneath the image's folder any more, when something was as it began (the volume let go, so the
// next way goes at once); gap has passed; or the deadline has. It waits on the mount table, not by
// a fixed pause: each change wakes it to look again. When nothing was mounted as it began, the
// way failed on the disk alone, which the mount table does not show, and it waits out the gap.
func settle(h host, until time.Time, gap time.Duration) error {
	end := h.now().Add(gap)
	if until.Before(end) {
		end = until
	}
	on, err := h.mounted()
	if err != nil {
		return err
	}
	held := len(on) > 0
	for h.now().Before(end) {
		changed, err := h.wait(end)
		if err != nil {
			return err
		}
		if !changed || !held {
			continue
		}
		if on, err = h.mounted(); err != nil || len(on) == 0 {
			return err
		}
	}
	return nil
}
