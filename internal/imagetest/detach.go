package imagetest

import (
	"errors"
	"fmt"
	"slices"
	"strings"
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

// Ejects is the plan every image's cleanup takes: hdiutil's detach, three times, as it fails once
// in a while on a busy Mac ("Resource busy") and passes on the next try, and last hdiutil's forced
// detach, which unmounts the volume however busy it is, tried again until 30 s have passed, and 8
// times at least, as many as fit in 30 s had each way taken no time. diskarbitrationd and the
// system's own disk helpers hold a volume just used for a short while (go-files#55), so a wait
// between two ways, of 3 s at most, lets them go first. On a hosted macOS runner they hold an image
// for longer, and each way can take seconds to fail, so the count, not the 30 s, is what leaves the
// forced detach its tries there. No way is diskutil's: diskutil asks storagekitd, the system's
// StorageKit daemon, which runs as root. On a hosted runner its eject hung 20 s to 34 s and failed,
// and storagekitd went on holding the image's raw disk open for minutes after, so every forced
// detach failed busy until the test was red (go-files' daily run 49693680610, and the
// v0.31.0 tier's job 153131201911). hdiutil asks diskarbitrationd and the image's own helper, never
// storagekitd; and a forced detach forces an unmount, not another process's open of the device
// node, so once storagekitd holds the disk no way of hdiutil's takes it off. Once the image is off
// its diskimages-helper, which hdiutil attach started with the test's environment, is waited for, 30 s
// at most: it outlives the detach that took its image off for a while, and a test binary whose
// TestMain is childtest.Main ends it, red, when it is still there as the tests end (go-files PR
// 126, run 46998116665, macos-latest).
func Ejects() Plan {
	return Plan{
		Ways: [][]string{
			{"/usr/bin/hdiutil", "detach"},
			{"/usr/bin/hdiutil", "detach"},
			{"/usr/bin/hdiutil", "detach"},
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
// holds the image, by its folder and by its disk ("" where none is known), for a red; the process
// id of the image's helper, as the listing names it, or 0 where it names none; and wait until a
// process has exited, or until a time, whichever comes first, and say which; whether the run is
// a GitHub Actions job's, GITHUB_ACTIONS "true", as a hosted runner's is; and each process root's
// lsof names with a device node of the image's disks open; where an excused hold's fixed line is
// reported, for the job log; and the process id of each diskimages-helper the run started that the
// listing names for no image attached; and the run's mark, for an excused hold's line; and, for the
// log alone, the disks the last listing named for the image, with each process root's lsof names on
// them now, no other command run first, and what it said where it could not look; and the times of its commands since the last try. The
// system's is in the files of each system.
type host struct {
	run     func(way []string, disk string) ([]byte, error)
	disk    func() (string, error)
	mounted func() ([]string, error)
	wait    func(until time.Time) (changed bool, err error)
	now     func() time.Time
	holders func(disk string) string
	helper  func() (int, error)
	exited  func(pid int, until time.Time) (bool, error)
	hosted  bool
	holding func(disk string) ([]Holder, error)
	report  func(line string) error
	loose   func() ([]int, error)
	mark    func() string
	atOnce  func() (disks []string, on []Holder, said string, err error)
	laps    *laps
}

// detach takes the image at img off by the first of p's ways that does, as Plan says. A way that
// passes and leaves the image listed is looked at again, as looked says, and still listed (an
// eject that unmounted the volume and kept the disk) counts as failed. Between two ways it waits,
// as settle says, never past the deadline, but for a try of the last way owed past it, as
// lastTries says, which waits the gap. Each way after the first runs on the disk the listing names
// for the image right before it, not on one read before the wait: an image can come off during the
// wait, as an eject that failed lands later, and macOS hands its freed disk number to the next image
// attached, which a way on the old number would take off. One the listing names no more came off
// while waited for, or by the way just run, only where nothing is mounted on or beneath mnt any more,
// as listed says; one still not named, or named with no disk, when listed's looks end is an error,
// and no way runs after it.
// Tries that failed before the image came off are logged, not
// failed: the rule was judged before the cleanup, and a cleanup that got there is not the rule's
// result. When the image is still attached once the deadline has passed and the last way has had
// its tries, the test fails, says it is the image's cleanup, not the rule, names every try with
// when it began and how long it took, and names what is mounted on or beneath mnt and what holds
// it. It says too whom root's lsof named right after each try, as seenAtOnce says, and when each
// command since the last try ran, as laps says; neither decides anything. The one hold that is not
// red is storagekitd's alone, on a hosted runner, as excused says: the
// system's StorageKit daemon opens each new image's raw disk itself, and no way of hdiutil's
// revokes that open (go-files' daily run 49787054821, macos-26-intel). Its fixed line is reported once by
// h.report, as heldLine says, the hold is logged and kept for Excused, and the test goes on; a line
// that cannot be reported is red. A wait that fails (the mount table cannot
// be read or watched) is not a cleanup that got
// there: the ways left are each tried once with no wait, so hdiutil's detach still runs, and the
// test fails with the wait's error, the image off or not. An image the first look does not name is
// looked for again, as listed says, and one not attached, with nothing mounted on or beneath mnt,
// is left as it is. Where p has a Helper wait, the image's helper is read from the listing once
// the image is found attached, before any way runs, as the listing no longer names it once the
// image is off; one that cannot be read fails the test. An image that came off has its helper
// waited for, as helperGone says.
func detach(t testing.TB, h host, img, mnt string, p Plan) {
	t.Helper()
	first := h.now()
	s := schedule{p: p, until: first.Add(p.Within), last: lastTries(p)}
	disk, err := look(h, mnt, nil, s.until, p.Gap)
	pid := helperOf(t, h, img, disk, err, p)
	wasOn := err == nil && disk != ""
	var failed []string
	var waitErr error
	for i := 0; err == nil && disk != "" && len(p.Ways) > 0; i++ {
		if i >= len(p.Ways) && waitErr != nil || s.done(i, h.now()) {
			break
		}
		if i > 0 && waitErr == nil {
			waitErr = settle(h, s.by(i, h.now()), p.Gap)
		}
		if i > 0 {
			if disk, err = look(h, mnt, waitErr, s.until, p.Gap); err == nil && disk == "" {
				t.Logf("the image's cleanup, not the rule: %s came off while it was waited for, after %d tries failed:\n%s", img, len(failed), strings.Join(failed, "\n"))
			}
			if err != nil || disk == "" {
				break
			}
		}
		way := p.Ways[min(i, len(p.Ways)-1)]
		began := h.now()
		out, runErr := h.run(way, disk)
		took := h.now().Sub(began)
		h.laps.tryEnded()
		seen := seenAtOnce(h, runErr)
		was := disk
		if disk, err, waitErr = looked(h, mnt, runErr == nil, waitErr, s.until, p.Gap); err == nil && disk == "" {
			if len(failed) > 0 {
				t.Logf("the image's cleanup, not the rule: %s came off by %s after %d tries failed:\n%s", img, strings.Join(way, " "), len(failed), strings.Join(failed, "\n"))
			}
			break
		}
		if runErr == nil {
			runErr = errors.New("it passed, and the image is still attached")
		}
		failed = append(failed, fmt.Sprintf("at %s, took %s: %s %s: %v: %s%s", began.Sub(first).Round(time.Millisecond), took.Round(time.Millisecond), strings.Join(way, " "), was, runErr, strings.TrimSpace(string(out)), seen))
	}
	if waitErr != nil {
		t.Errorf("the image's cleanup, not the rule: %s: the wait between two ways failed, so each way was tried once with none: %v", img, waitErr)
	}
	switch {
	case err != nil:
		t.Errorf("the image's cleanup, not the rule: %s: %v; tries that failed:\n%s%s", img, err, strings.Join(failed, "\n"), h.laps.since())
	case disk != "":
		on, merr := h.mounted()
		held, why := excused(h, disk, on, merr)
		helper := 0
		if prev, ok := holds.get(img); ok && prev.disk == disk && why == nil {
			// One line a hold: a cleanup of this test binary excused this image on this disk
			// already, and wrote its line, so this one, registered twice or run again, writes none.
			held, helper = prev.holder, prev.helper
		} else if why == nil {
			// The helper as the listing names it now, at the excuse, not as it was before the
			// ways: the line says which process serves the disk, and 0 where the listing names
			// none, or cannot be read, which spares nothing.
			now, herr := h.helper()
			if herr == nil {
				helper = now
			}
			if err := h.report(heldLine(held, disk, helper, h.mark(), t.Name())); err != nil {
				why = fmt.Errorf("the hold is %s's alone (pid %d), and its line was not reported: %w", storageKit, held.PID, err)
			}
		}
		if why == nil {
			holds.put(img, heldImage{disk: disk, holder: held, helper: helper})
			t.Logf(cleanupOf+"%s is still attached as %s %s after it was first tried, held by %s alone (pid %d), whose line is in the job log, and every way to take it off failed:\n%s",
				img, disk, h.now().Sub(first).Round(time.Millisecond), storageKit, held.PID, strings.Join(failed, "\n"))
			break
		}
		after := h.now().Sub(first).Round(time.Millisecond)
		who := h.holders(disk) // before the times are read, so its own commands are among them
		t.Errorf("the image's cleanup, not the rule: %s is still attached as %s %s after it was first tried, and every way to take it off failed:\n%s\nmounted on or beneath %s: %q (%v); what holds it:\n%s\nnot storagekitd's hold alone: %v%s",
			img, disk, after, strings.Join(failed, "\n"), mnt, on, merr, who, why, h.laps.since())
	case wasOn:
		helperGone(t, h, img, pid, p.Helper)
	}
}

// seenAtOnce is whom root's lsof names on the image's disks right after a try that failed, and how
// long the read took, for that try's line in the log or the red. It is asked before anything else
// runs, as a hold can end within seconds, and diskutil, which asks storagekitd, never runs before
// it. What lsof or sudo said on its standard error is there too, as each exits 1 both where nobody
// has a node open and where it could not look. It decides nothing: excused's own read, at the
// deadline, is the one that does. It is asked on a hosted runner alone, where sudo needs no
// password, and only of a try whose command failed, with runErr: it is "" anywhere else, and after a
// way that passed and left the image listed.
func seenAtOnce(h host, runErr error) string {
	if runErr == nil || !h.hosted {
		return ""
	}
	began := h.now()
	disks, hs, why, err := h.atOnce()
	said := fmt.Sprintf("; right after it, root's lsof on %s, in %s, ", strings.Join(disks, " "), h.now().Sub(began).Round(time.Millisecond))
	switch {
	case err != nil:
		return said + "failed: " + err.Error()
	case len(hs) == 0:
		said += "named nobody"
	default:
		said += fmt.Sprintf("named %+v", hs)
	}
	if why != "" && h.hosted == false {
		said += fmt.Sprintf(", and said %q", why)
	}
	return said
}

// cleared takes the image at img off by p, as detach does, and answers once the listing names no
// disk from img, so a make run next never runs over it. detach takes an image the listing does not
// name, with nothing mounted on or beneath mnt, as not attached (listed), and an image the listing
// stops naming after a way, with nothing mounted there, as off (looked); hdiutil's listing can miss an image a moment after the
// attach that put it on has returned, and hdiutil create's own attach mounts nothing, so its
// half-made image can be taken as off while it is still attached (go-files run 47579315121,
// macos-latest: the next make found it attached). So it looks again after detach, and while the
// listing still names the image it waits on the mount table, p's Gap at most, and takes it off by
// p again, until p's Within has passed from its start: the bound of detach, not one of its own.
// The image still named then is its error, which says so, and matches ErrHeld where detach excused
// the hold; a look or a wait that fails is its error too. A detach that fails is t's Errorf, as
// detach says.
func cleared(t testing.TB, h host, img, mnt string, p Plan) error {
	t.Helper()
	first := h.now()
	until := first.Add(p.Within)
	detach(t, h, img, mnt, p)
	for {
		disk, err := look(h, mnt, nil, until, p.Gap)
		switch {
		case err == nil && disk == "":
			return nil
		case err != nil && !errors.Is(err, errNoDisk):
			return err
		case !h.now().Before(until) && err != nil:
			return fmt.Errorf("%s is not off %s after its detach began: %w", img, h.now().Sub(first).Round(time.Millisecond), err)
		case !h.now().Before(until) && Excused(t, img, disk):
			return fmt.Errorf("%s is still attached as %s %s after its detach began: %w", img, disk, h.now().Sub(first).Round(time.Millisecond), ErrHeld)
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
			detach(t, h, img, mnt, again)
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

// helperGone waits, once the image img, found attached, is off, for its helper, the process pid,
// and for each diskimages-helper the run started that the listing names for no image attached, to
// exit, until bound has passed from the wait's start; where bound is none there is no wait, and no
// look for one; where pid is 0 the listing named the image no helper. hdiutil create -fs attaches
// the image it makes to put its file system on, and that attach's helper, which carries the test's
// environment too, is one the image's listing never names (go-files#205's run 49802205425, attempt
// 1, macos-latest: childtest ended a diskimages-helper the cleanup had not waited for). One still
// running then is logged, not failed: whether it outlives the tests is the run's check to say,
// childtest's where the package's TestMain is childtest.Main. A look or a wait that fails fails the
// test.
func helperGone(t testing.TB, h host, img string, pid int, bound time.Duration) {
	t.Helper()
	if bound <= 0 {
		return
	}
	began := h.now()
	loose, err := h.loose()
	if err != nil {
		t.Errorf("the image's cleanup, not the rule: %s came off, and the run's diskimages-helpers the listing names for no image could not be read: %v", img, err)
		loose = nil
	}
	waitGone := func(what string, pid int) {
		t.Helper()
		gone, err := h.exited(pid, began.Add(bound))
		switch {
		case err != nil:
			t.Errorf("the image's cleanup, not the rule: %s came off, and the wait for %s, pid %d, to exit failed: %v", img, what, pid, err)
		case !gone:
			t.Logf("the image's cleanup: %s came off, and %s, pid %d, was still running %s after", img, what, pid, h.now().Sub(began).Round(time.Millisecond))
		}
	}
	if pid != 0 {
		loose = slices.DeleteFunc(loose, func(p int) bool { return p == pid })
		waitGone("its helper", pid)
	}
	for _, p := range loose {
		waitGone("a diskimages-helper of the run's that the listing names for no image", p)
	}
}

// errNoDisk is a look at the listing that names the image with no disk yet, as hdiutil's can while
// an attach is still putting the image on.
var errNoDisk = errors.New("it is listed with no disk yet")

// look is the image's disk as the listing names it now, or "" when the image is off. One look that
// names no disk is not taken for the truth, as listed says, whichever look it is: the first, the one
// after a way or the one before. hdiutil's listing can miss an image that has been attached for
// seconds, and name it again in its next (go-files run 50963638497, macos-latest). Where a wait has
// failed, waitErr, it does not wait: a volume still mounted there is the error at once.
func look(h host, mnt string, waitErr error, until time.Time, gap time.Duration) (string, error) {
	if waitErr != nil {
		until, gap = h.now(), 0
	}
	disk, err := h.disk()
	return listed(h, mnt, disk, err, until, gap)
}

// listed is the image's disk after a look, disk and err, named none, as hdiutil's listing can miss
// an image that is attached, as it can name one for a while after its detach (looked). While a
// volume is mounted on or beneath mnt, or
// the listing names the image with no disk, it looks again after each wait on the mount table, of
// the gap at most, until the listing names the image's disk, or the later of the deadline, until,
// and a gap from its start has passed. Nothing mounted there, and the image not listed, is an
// image not attached: "". The listing alone tells that image from one attached with nothing mounted
// that it missed, so such a miss is still taken for off, but for cleared's look again before the next
// make. A volume still mounted there, and the image still not listed, is an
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
			return "", fmt.Errorf("the listing names no image from it, and %q is mounted on or beneath %s; what holds it:\n%s", on, mnt, h.holders(""))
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
// name an image for a while after its own detach printed it ejected and exited 0. Each of its looks
// is look's. It answers the disk last looked at, and waitErr, or the error of a wait of its own that
// failed.
func looked(h host, mnt string, passed bool, waitErr error, until time.Time, gap time.Duration) (disk string, err, _ error) {
	if disk, err = look(h, mnt, waitErr, until, gap); err != nil || disk == "" || !passed || waitErr != nil {
		return disk, err, waitErr
	}
	end := h.now().Add(gap)
	for h.now().Before(end) {
		if _, waitErr = h.wait(end); waitErr != nil {
			return disk, nil, waitErr
		}
		if disk, err = look(h, mnt, nil, until, gap); err != nil || disk == "" {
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
