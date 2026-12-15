package imagetest

import (
	"context"
	"os"
	"os/exec" //nolint:depguard // cli.process.1: the test makes, attaches and unmounts a disk image with hdiutil and diskutil; the module has no runner
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// On this Mac the wait between two ways wakes when the volume on the image's folder is unmounted,
// and ends there: the kqueue on the mount table is woken by the unmount, and getfsstat then lists
// nothing on the folder. An image is attached, the wait begins while it is mounted, and its first
// wait unmounts it; it must end on that one wake, not at the end of its gap. The image's own
// cleanup, Detach, then takes the unmounted image off by its disk, and waits for the image's
// diskimages-helper, which hdiutil info names while the image is attached, to exit: once Detach
// has run it is gone. Between the two, the image attached with nothing mounted, what holds it
// says nothing is mounted there or from its disk, and nothing of the test's holds it, as a Detach
// that skips must find; with its raw disk open in the test, lsof names it, and the test's holds
// it. hdiutil and diskutil are on every Mac, so nothing here skips.
//
// What it costs when this fails: the wait never wakes on the mount table, so every wait between
// two ways sits out its whole gap, and a cleanup that waits on a volume to let go never sees it;
// or the cleanup reads no helper, or ends before it exits, and a test binary whose TestMain is
// childtest.Main is red for the helper it finds still running (go-files PR 126, run 46998116665).
func TestOnMacOSTheWaitWakesWhenTheVolumeIsUnmounted(t *testing.T) {
	t.Parallel()
	d, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	img, mnt := filepath.Join(d, "ext.dmg"), filepath.Join(d, "ext")
	var pid int
	// Registered before Detach, so it runs after it.
	t.Cleanup(func() {
		if pid == 0 || Held(img) { // held, its helper serves it still, and the skip says so
			return
		}
		if gone, err := exited(pid, time.Now()); !gone || err != nil {
			t.Errorf("the image's helper, pid %d, is still running once Detach has run (%v), and want it gone", pid, err)
		}
	})
	// Registered before the make, as MadeAgain wants: a make that fails busy may leave its image attached.
	t.Cleanup(func() { Detach(t, img, mnt, Ejects()) })
	ext := func(ctx context.Context, kind, path string) error { return Make(ctx, kind, "8m", "ext", path) }
	if err := MadeAgain(t, ext, "APFS", img, mnt); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(mnt, 0o700); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.CommandContext(t.Context(), "/usr/bin/hdiutil", "attach", "-nobrowse", "-mountpoint", mnt, img).CombinedOutput(); err != nil { //nolint:gosec // G204: hdiutil by its full path, on the test's own folder
		t.Fatalf("hdiutil attach: %v: %s", err, out)
	}
	dev, p, err := attached(img)
	if dev == "" || p <= 0 || err != nil {
		t.Fatalf("hdiutil info names the attached image's disk %q and helper pid %d (%v), and want both", dev, p, err)
	}
	pid = p
	if on, err := mountsBeneath(mnt); err != nil || !slices.Equal(on, []string{mnt}) {
		t.Fatalf("getfsstat lists %q (%v) on or beneath %s after the attach, and want it alone", on, err, mnt)
	}

	h, done := system(img, mnt)
	defer func() {
		if err := done(); err != nil {
			t.Error(err)
		}
	}()
	var woke []bool
	wait := h.wait
	h.wait = func(until time.Time) (bool, error) {
		if len(woke) == 0 {
			if out, err := exec.CommandContext(t.Context(), "/usr/sbin/diskutil", "unmount", mnt).CombinedOutput(); err != nil { //nolint:gosec // G204: diskutil by its full path, on the test's own folder
				t.Fatalf("diskutil unmount: %v: %s", err, out)
			}
		}
		changed, err := wait(until)
		woke = append(woke, changed)
		return changed, err
	}
	if err := settle(h, h.now().Add(time.Hour), 30*time.Second); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(woke, []bool{true}) {
		t.Errorf("the waits woke %v, and want one, woken by the unmount", woke)
	}
	if on, err := mountsBeneath(mnt); err != nil || len(on) != 0 {
		t.Errorf("getfsstat lists %q (%v) on or beneath %s once the wait ended, and want nothing", on, err, mnt)
	}
	if got, outside := holders(mnt, dev); !outside || !strings.HasPrefix(got, "nothing is mounted there") || !strings.Contains(got, "nothing is mounted from "+dev) {
		t.Errorf("the holders of an unmounted image are %q (nothing of the test's: %v), and want that nothing is mounted there, or from its disk %s, with no lsof of the volume beneath, and that nothing of the test's holds it", got, outside, dev)
	}
	// The same image with its raw disk open in this process: the test's, so a Detach stays red.
	raw := "/dev/r" + strings.TrimPrefix(dev, "/dev/")
	f, err := os.Open(raw)
	if err != nil {
		t.Fatalf("opening the image's raw disk: %v", err)
	}
	got, outside := holders(mnt, dev)
	if err := f.Close(); err != nil {
		t.Error(err)
	}
	if outside || !strings.Contains(got, raw) {
		t.Errorf("the holders of an unmounted image whose raw disk %s this test has open are %q (nothing of the test's: %v), and want lsof to name it, and the test's to hold it", raw, got, outside)
	}
}
