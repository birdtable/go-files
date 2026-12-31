package imagetest

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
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
// has run it is gone, or it is the helper an excused hold's line names, which serves the disk as
// long as storagekitd alone holds it, on a hosted runner (helperGoneOrHeld). Between the two, the
// image attached with nothing mounted, what holds it says nothing is mounted there, or anywhere from its disk; with its raw disk open in the test,
// lsof names the test's process on it, as a red where the disk stays held must. The volume is
// unmounted by umount, which asks the kernel alone, not by diskutil, which asks storagekitd: a
// diskutil unmount here came before storagekitd held the image's raw disk past every way of its
// cleanup (go-files' daily run 49693680610). hdiutil and umount are on every Mac, so
// nothing here skips.
//
// What it costs when this fails: the wait never wakes on the mount table, so every wait between
// two ways sits out its whole gap, and a cleanup that waits on a volume to let go never sees it;
// or the cleanup reads no helper, or ends before it exits, and a test binary whose TestMain is
// childtest.Main is red for the helper it finds still running (go-files PR 126, run 46998116665).
func TestOnMacOSTheWaitWakesWhenTheVolumeIsUnmounted(t *testing.T) {
	t.Parallel()
	Turn(t)
	d, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	img, mnt := filepath.Join(d, "ext.dmg"), filepath.Join(d, "ext")
	var dev string
	var pid int
	// Registered before Detach, so it runs after it.
	t.Cleanup(func() {
		if pid == 0 {
			return
		}
		helperGoneOrHeld(t, img, dev, pid, exited)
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
	if out, err := exec.CommandContext(t.Context(), "/usr/bin/hdiutil", "attach", "-nobrowse", "-noautoopen", "-mountpoint", mnt, img).CombinedOutput(); err != nil { //nolint:gosec // G204: hdiutil by its full path, on the test's own folder
		t.Fatalf("hdiutil attach: %v: %s", err, out)
	}
	Quiet(t, mnt)
	if dev, pid, err = attached(img); dev == "" || pid <= 0 || err != nil {
		t.Fatalf("hdiutil info names the attached image's disk %q and helper pid %d (%v), and want both", dev, pid, err)
	}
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
			if out, err := exec.CommandContext(t.Context(), "/sbin/umount", mnt).CombinedOutput(); err != nil { //nolint:gosec // G204: umount by its full path, on the test's own folder
				t.Fatalf("umount: %v: %s", err, out)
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
	if got := holders(nil, mnt, dev); !strings.HasPrefix(got, "nothing is mounted there") || !strings.Contains(got, "mounted from "+dev) || !strings.Contains(got, "anywhere: [] (<nil>)") {
		t.Errorf("the holders of an unmounted image are %q, and want that nothing is mounted there, or anywhere from its disk %s, with no lsof of the volume beneath", got, dev)
	}
	// The same image with its raw disk open in this process: lsof names this process on it.
	raw := "/dev/r" + strings.TrimPrefix(dev, "/dev/")
	f, err := os.Open(raw)
	if err != nil {
		t.Fatalf("opening the image's raw disk: %v", err)
	}
	got := holders(nil, mnt, dev)
	namesUsAtOnce(t, h, dev)
	if err := f.Close(); err != nil {
		t.Error(err)
	}
	if !slices.ContainsFunc(strings.Split(got, "\n"), func(l string) bool {
		return strings.Contains(l, " "+strconv.Itoa(os.Getpid())+" ") && strings.HasSuffix(l, " "+raw)
	}) {
		t.Errorf("the holders of an unmounted image whose raw disk %s this test has open are %q, and want a line of lsof naming this process, %d, on it", raw, got, os.Getpid())
	}
}

// Root's holders are asked of every disk diskutil's listing names, an APFS image's container
// beside its own disk, by each one's block and raw node; and a listing that fails is the error, with
// lsof never asked, so a holder of the container alone is never unseen.
//
// What it costs when this fails: storagekitd on the image's disk alone is excused while a second
// process holds its container, the shape go-files' daily run 49787054821 had beside again.dmg; or
// a failed listing narrows lsof to the one disk, and the same hold passes unseen.
func TestRootsHoldersAreAskedOfEveryDiskTheListingNamesAndAFailedListingIsAnError(t *testing.T) {
	t.Parallel()
	const own, container = "/dev/disk990", "/dev/disk991"
	var asked []string
	list := func(d string) ([]string, error) { return []string{d, container}, nil }
	ask := func(nodes []string) ([]byte, error) {
		asked = nodes
		return []byte("p260\ncstoragekitd\nu0\nf3\n"), nil
	}
	got, err := rootHoldersBy(own, list, ask)
	if err != nil || !slices.Equal(got, []Holder{{Command: "storagekitd", PID: 260, UID: 0}}) {
		t.Errorf("rootHoldersBy = %+v, %v, and want storagekitd as root", got, err)
	}
	if want := []string{own, "/dev/rdisk990", container, "/dev/rdisk991"}; !slices.Equal(asked, want) {
		t.Errorf("lsof was asked of %q, and want %q, the container's nodes among them", asked, want)
	}
	asked = nil
	failed := func(string) ([]string, error) { return []string{own}, errors.New("exit status 1: Could not find disk") }
	got, err = rootHoldersBy(own, failed, ask)
	if err == nil || !strings.Contains(err.Error(), "diskutil list "+own) || got != nil {
		t.Errorf("a failed listing: rootHoldersBy = %+v, %v, and want the listing's error", got, err)
	}
	if asked != nil {
		t.Errorf("a failed listing asked lsof of %q, and want lsof not asked", asked)
	}
}

// The run's loose diskimages-helpers are those it started, read by their name, that the listing
// names for no image attached; the run's helpers are read before the listing, and the listing not
// read where the run has none; either read failing is the error.
//
// What it costs when this fails: a cleanup waits for no helper of hdiutil create -fs's, which the
// image's listing never names, and childtest ends it and fails a run whose every test passed
// (go-files#205's run 49802205425, attempt 1, macos-latest: pid 9661); or it waits 30 s for the
// helper of each other image still attached.
func TestTheRunsLooseHelpersAreThoseItStartedThatNoAttachedImageNames(t *testing.T) {
	t.Parallel()
	no := errors.New("no")
	for _, c := range []struct {
		name      string
		marked    []int
		markedErr error
		named     []int
		namedErr  error
		want      []int
		err       error
		asked     []string
	}{
		{"one loose", []int{9661, 812}, nil, []int{812, 77}, nil, []int{9661}, nil, []string{"marked diskimages-helper", "named"}},
		{"all named", []int{812}, nil, []int{812}, nil, nil, nil, []string{"marked diskimages-helper", "named"}},
		{"none started", nil, nil, []int{812}, nil, nil, nil, []string{"marked diskimages-helper"}},
		{"marked fails", nil, no, nil, nil, nil, no, []string{"marked diskimages-helper"}},
		{"named fails", []int{9661}, nil, nil, no, nil, no, []string{"marked diskimages-helper", "named"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			var asked []string
			got, err := looseBy(func(name string) ([]int, error) {
				asked = append(asked, "marked "+name)
				return slices.Clone(c.marked), c.markedErr
			}, func() ([]int, error) {
				asked = append(asked, "named")
				return c.named, c.namedErr
			})
			if !errors.Is(err, c.err) || !slices.Equal(got, c.want) || !slices.Equal(asked, c.asked) {
				t.Errorf("looseBy = %v, %v, asking %q, and want %v, %v, asking %q", got, err, asked, c.want, c.err, c.asked)
			}
		})
	}
}

// namesUsAtOnce fails t unless root's lsof, asked as right after a try, of the disks the last listing
// named and with no diskutil, names this process, which has the raw disk of the APFS image on dev
// open, and was asked about the image's container too. Off a hosted runner it asks nothing, as sudo
// may want a password there.
func namesUsAtOnce(t *testing.T, h host, dev string) {
	t.Helper()
	if !h.hosted {
		return
	}
	_, lerr := h.disk()
	disks, seen, _, err := h.atOnce()
	if lerr != nil || err != nil || len(disks) != 2 || disks[0] != dev || !slices.ContainsFunc(seen, func(p Holder) bool { return p.PID == os.Getpid() }) {
		t.Errorf("right after a look (%v), root's lsof on %q names %+v (%v), and want the image's disk %s and its container asked about, and this process, %d, named", lerr, disks, seen, err, dev, os.Getpid())
	}
	// A node that is gone: exit 1, as where nobody has it open, and lsof says why.
	gone := dev + "-gone"
	if out, said, err := rootLsof(nil, []string{gone}); err != nil || len(out) != 0 || !strings.Contains(said, gone) {
		t.Errorf("root's lsof on %s, which is not there, is %q, said %q (%v), and want no holder and what lsof said of it", gone, out, said, err)
	}
}

// The whole disks of an image are its own and an APFS container's, each once, as hdiutil info names
// them beside their slices, and by a slice alone where it names no whole disk.
//
// What it costs when this fails: the read right after a try asks lsof about the image's own disk
// alone, and its log says nobody held a disk whose container a process had open.
func TestTheWholeDisksOfAnImageAreItsOwnAndItsContainersOnce(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ devs, want []string }{
		{nil, nil},
		{[]string{"/dev/disk7", "/dev/disk7s1"}, []string{"/dev/disk7"}},
		{[]string{"/dev/disk7", "/dev/disk7s1", "/dev/disk18", "/dev/disk18s1"}, []string{"/dev/disk7", "/dev/disk18"}},
		{[]string{"/dev/disk7s1"}, []string{"/dev/disk7"}},
	} {
		if got := wholeDisks(c.devs); !slices.Equal(got, c.want) {
			t.Errorf("wholeDisks(%q) = %q, and want %q", c.devs, got, c.want)
		}
	}
}
