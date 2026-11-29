package imagetest

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"
)

// Plan is how a detach takes an image off: the ways it tries, in order, each a program by its full
// path and its arguments, given the image's own disk last; the deadline from its start, Within;
// and the most one wait between two ways lasts, Gap, which is also the most a way that passed waits
// for the listing to let the image go. Every way is tried once, however short Within is; after the
// last, it is tried again after each wait, until Within has passed.
type Plan struct {
	Ways   [][]string
	Within time.Duration
	Gap    time.Duration
}

// Ejects is the plan every image's cleanup takes: diskutil's forced eject, three times, as it fails
// once in a while on a busy Mac ("Resource busy") and passes on the next try, and last hdiutil's
// forced detach, which goes to the image's device by another road and takes it off even when busy,
// tried again until 30 s have passed. diskarbitrationd and the system's own disk helpers hold a
// volume just used for a short while (go-files#55), so a wait between two ways, of 3 s at most,
// lets them go first.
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
	}
}

// host is what a detach asks the system: run a way on the image's disk; the image's own disk, or
// "" when it is off; every mount point on or beneath the image's folder; wait until the mount
// table may have changed, or until a time, whichever comes first, and say which; the time; and
// what holds the image's folder, for a red. The system's is in the files of each system.
type host struct {
	run     func(way []string, disk string) ([]byte, error)
	disk    func() (string, error)
	mounted func() ([]string, error)
	wait    func(until time.Time) (changed bool, err error)
	now     func() time.Time
	holders func() string
}

// detach takes the image at img off by the first of p's ways that does, as Plan says. A way that
// passes and leaves the image listed is looked at again, as looked says, and still listed (an
// eject that unmounted the volume and kept the disk) counts as failed. Between two ways it waits,
// as settle says, never past the deadline. Tries that
// failed before the image came off are logged, not failed: the rule was judged before the cleanup,
// and a cleanup that got there is not the rule's result. When the image is still attached at the
// deadline, the test fails, says it is the image's cleanup, not the rule, and names what is
// mounted on or beneath mnt and what holds it. A wait that fails (the mount table cannot be read or
// watched) is not a cleanup that got there: the ways left are each tried once with no wait, so
// hdiutil's detach still runs, and the test fails with the wait's error, the image off or not. An
// image not attached is left as it is.
func detach(t testing.TB, h host, img, mnt string, p Plan) {
	t.Helper()
	until := h.now().Add(p.Within)
	disk, err := h.disk()
	var failed []string
	var waitErr error
	for i := 0; err == nil && disk != "" && len(p.Ways) > 0; i++ {
		if i >= len(p.Ways) && (waitErr != nil || !h.now().Before(until)) {
			break
		}
		if i > 0 && waitErr == nil {
			waitErr = settle(h, until, p.Gap)
		}
		way := p.Ways[min(i, len(p.Ways)-1)]
		out, runErr := h.run(way, disk)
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
		failed = append(failed, fmt.Sprintf("%s %s: %v: %s", strings.Join(way, " "), was, runErr, strings.TrimSpace(string(out))))
	}
	if waitErr != nil {
		t.Errorf("the image's cleanup, not the rule: %s: the wait between two ways failed, so each way was tried once with none: %v", img, waitErr)
	}
	switch {
	case err != nil:
		t.Errorf("the image's cleanup, not the rule: %s: %v; tries that failed:\n%s", img, err, strings.Join(failed, "\n"))
	case disk != "":
		on, merr := h.mounted()
		t.Errorf("the image's cleanup, not the rule: %s is still attached as %s %s after it was first tried, and every way to take it off failed:\n%s\nmounted on or beneath %s: %q (%v); what holds it:\n%s",
			img, disk, p.Within, strings.Join(failed, "\n"), mnt, on, merr, h.holders())
	}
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
