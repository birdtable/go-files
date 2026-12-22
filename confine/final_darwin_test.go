package confine

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec" //nolint:depguard // cli.process.1: the test makes and attaches an HFS+ disk image with hdiutil; the module has no runner
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/birdtable/go-files/internal/imagetest"
	"golang.org/x/sys/unix"
)

// finalFoldersOnly is whether Final answers only a folder here, and refuses a file: macOS does, as F_GETPATH answers the name of a file looked at last.
const finalFoldersOnly = true

// finalLinkRaceCalls is how many times the link, look and unlink race test calls Final.
const finalLinkRaceCalls = finalRaceCalls

func TestOnMacOSFinalAnswersOneNameThroughTheDataVolumesFirmlink(t *testing.T) {
	t.Parallel()
	tmp := finalTemp(t)
	data := "/System/Volumes/Data" + tmp
	if got := finalOK(t, data); got != tmp {
		t.Errorf("Final(%q) = %q, and want the name through the firmlink %q", data, got, tmp)
	}
}

func TestOnMacOSFinalOfANameThisAccountMayNotReadIsErrPermission(t *testing.T) {
	t.Parallel()
	tmp := finalTemp(t)
	file, folder := filepath.Join(tmp, "file"), filepath.Join(tmp, "folder")
	if err := os.WriteFile(file, nil, 0); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(folder, 0o300); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(folder, 0o700) })
	// A file is no folder, so it is refused at its open, before its access is asked.
	if got, err := Final(file); !errors.Is(err, errFinalNotFolder) || got != "" {
		t.Errorf("Final of %s, a file this account may not read = %q, %v, and want errFinalNotFolder", file, got, err)
	}
	got, err := Final(folder)
	if os.Geteuid() == 0 {
		if err != nil || got != folder {
			t.Errorf("Final of %s as root = %q, %v, and want its own name", folder, got, err)
		}
		return
	}
	if pe, ok := errors.AsType[*fs.PathError](err); !ok || pe.Path != folder || !errors.Is(err, fs.ErrPermission) {
		t.Errorf("Final of %s, which this account may not read: %v, and want an *fs.PathError naming it, matching fs.ErrPermission", folder, err)
	}
}

// volume makes a 20 MB disk image img of the file system kind, hdiutil's -fs, which needs no root,
// attaches it on mnt, a folder it makes, and checks that fstatfs names mnt's volume want. It is
// taken off when the test ends, however the test ends, by imagetest.Detach with imagetest.Ejects,
// the one way trust's and confine's tests take an image off (go-files#55, go-files#57): the cleanup
// is registered before the image is made, as hdiutil create attaches the image it makes and may
// fail with it still attached ("Resource busy"), and it finds the image by its path (go-files#41).
// As cleanups run last registered first, a volume attached beneath another comes off before it
// only where its detach is registered after the other's, as the HFS+ test's nested APFS image does.
// Its caller has the turn at the images (imagetest.Turn), taken once for the test and not here, as a
// test may have two.
// hdiutil is on every Mac, so nothing here skips: a Mac that cannot make or attach one fails the test.
func volume(t testing.TB, kind, want, img, mnt string) {
	t.Helper()
	volumeMadeBy(t, makeImage, kind, want, img, mnt)
}

// volumeMadeBy is volume, with the image made by makeImg. A make that fails busy is the image's
// make, not the rule: imagetest.MadeAgain logs it, takes off the image it may have left attached,
// as the cleanup takes it off, waits until hdiutil's listing names it no more, removes its file,
// and makes the image again, imagetest.MakeTries times in all. Any other failure, the last busy
// one, a detach between two makes that fails, and a half-made image still listed at the detach's
// deadline, fail the test.
func volumeMadeBy(t testing.TB, makeImg func(ctx context.Context, kind, img string) error, kind, want, img, mnt string) {
	t.Helper()
	t.Cleanup(func() { imagetest.Detach(t, img, mnt, imagetest.Ejects()) })
	if err := imagetest.MadeAgain(t, makeImg, kind, img, mnt); err != nil {
		t.Fatal(err)
	}
	attach(t, want, img, mnt)
}

// makeImage makes the 20 MB disk image img of the file system kind with hdiutil, which takes some
// 6 s on a quiet Mac whatever the kind, so a test that needs two makes the second while it uses
// the first. A make that fails "Resource busy" matches imagetest.ErrMakeBusy.
func makeImage(ctx context.Context, kind, img string) error {
	return imagetest.Make(ctx, kind, "20m", "final", img)
}

// attach is volume's attach of img, made, on mnt, a folder it makes. It registers no cleanup: its
// caller registered the image's detach before the image was made, once, by the image's path. The
// kernel names the mount point with its links resolved (a temp folder below /var/folders is
// /private/var/folders to it), so the volume must be mounted on mnt's resolved path, exactly.
func attach(t testing.TB, want, img, mnt string) {
	t.Helper()
	if err := os.Mkdir(mnt, 0o700); err != nil {
		t.Fatal(err)
	}
	on, err := filepath.EvalSymlinks(mnt)
	if err != nil {
		t.Fatal(err)
	}
	if out, err := exec.CommandContext(t.Context(), "/usr/bin/hdiutil", "attach", "-nobrowse", "-noautoopen", "-mountpoint", mnt, img).CombinedOutput(); err != nil { //nolint:gosec // G204: hdiutil by its full path, on the test's own folder
		t.Fatalf("hdiutil attach: %v: %s", err, out)
	}
	var st unix.Statfs_t
	if err := unix.Statfs(mnt, &st); err != nil || unix.ByteSliceToString(st.Fstypename[:]) != want || unix.ByteSliceToString(st.Mntonname[:]) != on {
		t.Fatalf("the image on %s: type %q on %q, %v, and want %s mounted on %s", mnt, unix.ByteSliceToString(st.Fstypename[:]), unix.ByteSliceToString(st.Mntonname[:]), err, want, on)
	}
	imagetest.Quiet(t, mnt)
}

// said is a test's TB that keeps what imagetest.Detach logs and fails instead of saying it.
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

// hfsLinked attaches a journaled HFS+ image on d/hfs (HFS+ gives a folder a second name only where
// it is journaled) and gives its folder d1/x a second name, d2/y, by link(2), as Time Machine
// does; it answers the volume, x and y.
func hfsLinked(t *testing.T, d string) (mnt, x, y string) {
	t.Helper()
	mnt = filepath.Join(d, "hfs")
	volume(t, "JHFS+", "hfs", filepath.Join(d, "hfs.dmg"), mnt)
	x, y = filepath.Join(mnt, "d1", "x"), filepath.Join(mnt, "d2", "y")
	for _, dir := range []string{x, filepath.Dir(y)} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := unix.Link(x, y); err != nil {
		t.Fatalf("link of the folder %s as %s on HFS+: %v", x, y, err)
	}
	return mnt, x, y
}

// finalRefusedWhileLooked checks that Final refuses p, matching errors.ErrUnsupported, and so does
// final with other looked at between the open and the read, as any process may look at it, after
// which F_GETPATH answers by that name.
func finalRefusedWhileLooked(t *testing.T, p, other string) {
	t.Helper()
	if got, err := Final(p); !errors.Is(err, errors.ErrUnsupported) || got != "" {
		t.Errorf("Final of %s = %q, %v, and want errors.ErrUnsupported", p, got, err)
	}
	lookThenRead := func(f *os.File) (string, error) {
		if _, err := os.Lstat(other); err != nil {
			return "", err
		}
		return finalOf(f)
	}
	if got, err := final(p, lookThenRead, os.Lstat); !errors.Is(err, errors.ErrUnsupported) || got != "" {
		t.Errorf("Final of %s, while %s is looked at = %q, %v, and want errors.ErrUnsupported", p, other, got, err)
	}
}

// What it costs when this fails: on an HFS+ volume, as a Time Machine disk is, a folder with a
// second name answers, and so does every name beneath it, by whichever of the folder's names any
// process looked at last, in another folder than the path's: a journal keys one file by two names.
// And a volume of a listed type attached beneath such a folder, which any account may attach on a
// folder it owns, is named through that folder by whichever of its names was looked at last, so
// one file there answers by two names.
//
// The two images, APFS beneath HFS+, are attached in a subtest, and once it has ended, its cleanups
// with it, neither is attached; an image no way takes off fails the test with its disk named. What
// that costs when it fails: the test fails now and then on a busy Mac for its cleanup, not for the
// rule, as main did on 28 Nov ("Resource busy"), or an image left attached passes the test, and
// stays attached for days, its folder held (go-files#41).
func TestOnMacOSFinalRefusesEveryNameOnAnHFSPlusVolumeAndBeneathIt(t *testing.T) {
	t.Parallel()
	d := finalTemp(t)
	outer, inner := filepath.Join(d, "hfs.dmg"), filepath.Join(d, "apfs.dmg")
	// The parent's cleanup runs once its parallel subtest has ended, and the subtest's cleanups with it.
	t.Cleanup(func() {
		for _, img := range []string{inner, outer} {
			imagetest.WantOff(t, "after the test that attached it ended", img)
		}
	})
	t.Run("nested", func(t *testing.T) {
		t.Parallel()
		imagetest.Turn(t) // one turn for the two images
		// The APFS image is made while the HFS+ one is made and used; a cleanup waits for it, so
		// a test that stops early leaves no hdiutil writing in its folder. Its detach is registered
		// first, to run after that wait: a test that stops before the image's own attach cancels
		// hdiutil create, which may leave the half-made image attached, and this takes it off. A
		// make that fails busy is made again, as volume's is (go-files run 46890582475).
		apfs := filepath.Join(d, "hfs", "d1", "x", "m") // x, as hfsLinked makes it, and the APFS volume mounted in it
		t.Cleanup(func() { imagetest.Detach(t, inner, apfs, imagetest.Ejects()) })
		var made sync.WaitGroup
		var madeErr error
		made.Go(func() { madeErr = imagetest.MadeAgain(t, makeImage, "APFS", inner, apfs) })
		t.Cleanup(made.Wait)
		mnt, x, y := hfsLinked(t, d)
		if filepath.Join(x, "m") != apfs {
			t.Fatalf("the APFS image is to be mounted on %s, and its early detach looks on %s", filepath.Join(x, "m"), apfs)
		}
		file, inside := filepath.Join(mnt, "file"), filepath.Join(x, "inside")
		for _, f := range []string{file, inside} {
			if err := os.WriteFile(f, nil, 0o600); err != nil {
				t.Fatal(err)
			}
		}
		for _, row := range []struct{ p, other string }{{mnt, y}, {file, y}, {x, y}, {inside, y}, {y, x}} {
			finalRefusedWhileLooked(t, row.p, row.other)
		}

		made.Wait()
		if madeErr != nil {
			t.Fatal(madeErr)
		}
		// The APFS image's detach once more, registered after the HFS+ image's in hfsLinked, so it
		// runs before it: the volume beneath comes off before the one it is mounted in. The early
		// one then finds nothing attached.
		t.Cleanup(func() { imagetest.Detach(t, inner, apfs, imagetest.Ejects()) })
		attach(t, "apfs", inner, apfs)
		beneath := filepath.Join(apfs, "file")
		if err := os.WriteFile(beneath, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		finalRefusedWhileLooked(t, beneath, y)
		finalRefusedWhileLooked(t, apfs, y)

		stuck := &said{TB: t}
		// The gap is a look's again, where the listing misses the image once: false is still tried once.
		imagetest.Detach(stuck, inner, apfs, imagetest.Plan{Ways: [][]string{{"/usr/bin/false"}}, Gap: imagetest.Ejects().Gap})
		if len(stuck.errs) != 1 || !strings.Contains(stuck.errs[0], inner+" is still attached as /dev/disk") {
			t.Errorf("no way took the image off, and the test failed with %q, and want one failure that it is still attached", stuck.errs)
		}
	})
}

// What it costs when this fails: a volume of a type not listed answers a name that may be no key,
// as msdos and exfat answer the spelling a name was first looked up by, not the stored one, so one
// file keys by two names across a remount.
func TestOnMacOSFinalRefusesEveryNameOnAVolumeOfATypeNotListed(t *testing.T) {
	t.Parallel()
	// /dev and /dev/fd are folders on devfs, so only the volume's type refuses them: /dev/null is
	// no folder, and the files rule refuses it whatever its volume.
	for _, p := range []string{"/dev", "/dev/fd", "/dev/null"} {
		if got, err := Final(p); !errors.Is(err, errors.ErrUnsupported) || got != "" {
			t.Errorf("Final of %s, on devfs = %q, %v, and want errors.ErrUnsupported", p, got, err)
		}
	}
	for _, fat := range []struct{ kind, want string }{{"MS-DOS", "msdos"}, {"ExFAT", "exfat"}} {
		t.Run(fat.want, func(t *testing.T) {
			t.Parallel()
			imagetest.Turn(t)
			d := finalTemp(t)
			mnt := filepath.Join(d, fat.want)
			volume(t, fat.kind, fat.want, filepath.Join(d, fat.want+".dmg"), mnt)
			file := filepath.Join(mnt, "File")
			if err := os.WriteFile(file, nil, 0o600); err != nil {
				t.Fatal(err)
			}
			for _, p := range []string{file, mnt} {
				if got, err := Final(p); !errors.Is(err, errors.ErrUnsupported) || got != "" {
					t.Errorf("Final of %s, on %s = %q, %v, and want errors.ErrUnsupported", p, fat.want, got, err)
				}
			}
		})
	}
}

// What it costs when this fails: Final of a FIFO, documented as a read of a name, opens it, and the
// open counts as a reader: a writer waiting in its open for a reader is let through, and its write,
// once Final has returned and no reader is left, is a broken pipe, EPIPE, and SIGPIPE in a program
// that has not ignored it. Final acts on what it names.
func TestOnMacOSFinalOfAFIFOLetsNoWaitingWriterThrough(t *testing.T) {
	t.Parallel()
	fifo := filepath.Join(finalTemp(t), "fifo")
	if err := unix.Mkfifo(fifo, 0o600); err != nil {
		t.Fatal(err)
	}
	// write is a writer's open of the FIFO that does not wait, as a waiting writer's open tries it
	// again and again: it is ENXIO while no reader holds the FIFO open, and opens once one does.
	write := func() (bool, error) {
		fd, err := unix.Open(fifo, unix.O_WRONLY|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
		if errors.Is(err, unix.ENXIO) {
			return false, nil
		}
		if err != nil {
			return false, err
		}
		return true, unix.Close(fd)
	}
	r, err := unix.Open(fifo, unix.O_RDONLY|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
	if err != nil {
		t.Fatal(err)
	}
	through, err := write()
	if err := errors.Join(err, unix.Close(r)); err != nil || !through {
		t.Fatalf("the control: a writer while a reader holds the FIFO: through %v, %v, and want it through, or this test shows nothing", through, err)
	}
	if through, err := write(); err != nil || through {
		t.Fatalf("the control: a writer with no reader: through %v, %v, and want ENXIO, or this test shows nothing", through, err)
	}
	var found atomic.Int64
	refused := finalRace(t, fifo, finalRaceCalls, func() bool {
		through, err := write()
		if through {
			found.Add(1)
		}
		return err == nil
	}, func(err error) bool { return errors.Is(err, errFinalNotFolder) })
	if refused != finalRaceCalls {
		t.Errorf("Final(%s), a FIFO, was refused %d times of %d, and want every one, as no folder", fifo, refused, finalRaceCalls)
	}
	if n := found.Load(); n != 0 {
		t.Errorf("a writer of %s found a reader %d times while Final was asked of it, and want none: Final opened the FIFO", fifo, n)
	}
}

// What it costs when this fails: a path through a file, file/x, reads as a name that is there and
// no folder, errors.ErrUnsupported, so a caller takes a path that is not there for one Final will
// not name; or a last name that is no folder keeps the open's bare ENOTDIR, which says nothing of
// why Final refused it.
func TestOnMacOSFinalTellsALastNameThatIsNoFolderFromAPathThroughOne(t *testing.T) {
	t.Parallel()
	tmp := finalTemp(t)
	file, folder := filepath.Join(tmp, "file"), filepath.Join(tmp, "folder")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(tmp, "link")
	if err := os.Symlink(folder, link); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{file, link} {
		if got, err := Final(p); !errors.Is(err, errFinalNotFolder) || got != "" {
			t.Errorf("Final of %s, there and no folder = %q, %v, and want errFinalNotFolder", p, got, err)
		}
	}
	through := filepath.Join(file, "x")
	got, err := Final(through)
	if pe, ok := errors.AsType[*fs.PathError](err); !ok || pe.Path != through || !errors.Is(err, unix.ENOTDIR) || errors.Is(err, errors.ErrUnsupported) || got != "" {
		t.Errorf("Final of %s, through a file = %q, %v, and want an *fs.PathError naming it, matching ENOTDIR and not errors.ErrUnsupported", through, got, err)
	}
}

// fatals is a test's TB whose Fatal ends only the goroutine it runs on, keeping what it said, and
// which keeps the cleanups registered on it for the test to run: so a test watches a helper stop
// and then runs what the helper left to be done.
type fatals struct {
	testing.TB
	said     []string
	cleanups []func()
}

func (f *fatals) Fatal(args ...any) {
	f.said = append(f.said, fmt.Sprint(args...))
	runtime.Goexit()
}

func (f *fatals) Fatalf(format string, args ...any) {
	f.said = append(f.said, fmt.Sprintf(format, args...))
	runtime.Goexit()
}

func (f *fatals) Cleanup(fn func()) {
	f.cleanups = append(f.cleanups, fn)
}

// What it costs when this fails: hdiutil create attaches the image it makes, to put a volume on
// it, and where it fails after that, as it does now and then on a busy Mac ("Resource busy"), the
// half-made image stays attached, its folder held, for days (go-files#41), and the test that made
// it fails for its cleanup, not for the rule. So volume registers the image's detach before it
// makes the image, and a make that fails with its image attached leaves no image attached.
func TestOnMacOSAVolumeWhoseMakeFailsWithItsImageAttachedLeavesNoImageAttached(t *testing.T) {
	t.Parallel()
	imagetest.Turn(t)
	d := finalTemp(t)
	img, mnt := filepath.Join(d, "half.dmg"), filepath.Join(d, "half")
	// This test's own detach, registered first, so it runs last: a red run leaves no image either.
	t.Cleanup(func() { imagetest.Detach(t, img, mnt, imagetest.Ejects()) })
	// A failure volume does not make again, as it does not match imagetest.ErrMakeBusy.
	busy := errors.New("hdiutil: create failed - Resource busy")
	halfMade := func(ctx context.Context, kind, img string) error {
		if err := makeImage(ctx, kind, img); err != nil {
			return err
		}
		// hdiutil create's own attach, to put the volume on the image, mounts nothing.
		if out, err := exec.CommandContext(ctx, "/usr/bin/hdiutil", "attach", "-nobrowse", "-noautoopen", "-nomount", img).CombinedOutput(); err != nil { //nolint:gosec // G204: hdiutil by its full path, on the test's own folder
			return fmt.Errorf("hdiutil attach -nomount: %w: %s", err, out)
		}
		return busy
	}
	f := &fatals{TB: t}
	done := make(chan struct{})
	go func() {
		defer close(done)
		volumeMadeBy(f, halfMade, "APFS", "apfs", img, mnt)
	}()
	<-done
	if len(f.said) != 1 || f.said[0] != busy.Error() {
		t.Fatalf("volume, its make failing with its image attached, stopped with %q, and want it stopped once, by the make's %q", f.said, busy)
	}
	if disk, err := imagetest.Disk(img); disk == "" || err != nil {
		t.Fatalf("the control: before volume's cleanups ran, %s is attached as %q (%v), and want it attached, or this test shows nothing", img, disk, err)
	}
	for _, fn := range slices.Backward(f.cleanups) {
		fn()
	}
	imagetest.WantOff(t, "after volume's cleanups ran, its make having failed with its image attached", img)
}

// madeAgainOrHeld says that volume, its first make failing busy with its image attached, did as it
// must, by what it stopped with, said, its makes, and ownBusy, those after the first that hdiutil
// itself failed busy: it did not stop, and made the image once more than those; or storagekitd alone
// held a half-made image past its cleanup's deadline, on a hosted runner, and it stopped once, by
// that error, with no make over the held image.
func madeAgainOrHeld(said []string, makes, ownBusy int) bool {
	if len(said) == 1 && strings.Contains(said[0], imagetest.ErrHeld.Error()) {
		return makes == 1+ownBusy
	}
	return len(said) == 0 && makes == 2+ownBusy
}

// What it costs when this fails: the test below is red on a hold its image's cleanup excused, or
// passes where the image was made over one still attached, or where any other failure stopped volume.
func TestAVolumeMadeAgainStopsWithNoRedOnAnExcusedHoldAlone(t *testing.T) {
	t.Parallel()
	held := "its half-made image is not off: " + imagetest.ErrHeld.Error()
	for _, c := range []struct {
		name           string
		said           []string
		makes, ownBusy int
		want           bool
	}{
		{"made again", nil, 2, 0, true},
		{"made again after hdiutil's own busy", nil, 3, 1, true},
		{"never made again", nil, 1, 0, false},
		{"held, and not made over", []string{held}, 1, 0, true},
		{"held after hdiutil's own busy, and not made over", []string{held}, 2, 1, true},
		{"held, and made over", []string{held}, 2, 0, false},
		{"held, and stopped by more", []string{held, "hdiutil attach: exit status 1"}, 1, 0, false},
		{"still attached, no hold excused", []string{"its half-made image is not off: it is still attached as /dev/disk9"}, 1, 0, false},
	} {
		if got := madeAgainOrHeld(c.said, c.makes, c.ownBusy); got != c.want {
			t.Errorf("%s: %t, and want %t", c.name, got, c.want)
		}
	}
}

// A make that fails busy is made again, imagetest.MakeTries times in all. One that fails busy with
// its half-made image attached, and then passes, leaves the half-made image off before the next
// make, the volume attached on its folder, and no red; one that fails busy every time stops the
// test once, by the last make's error, after imagetest.MakeTries makes. The makes after the first
// are hdiutil's own, which may fail busy too on a loaded Mac, and are made again as any is: they
// are counted, not failed (go-files runs 46908485793 and 46916825979, each attached at the third make).
// A half-made image storagekitd alone holds past its cleanup's deadline, on a hosted runner, is not
// made over, and volume stops, which is no red here: the hold's line is in the job log.
//
// What it costs when this fails: hdiutil create answers "Resource busy" now and then on a busy Mac
// and passes on the next try, and a confine test fails for its image's make, not for the rule
// (go-files main at 4193f91, run 46660946689, the msdos row); or a make that is never anything but
// busy is tried on and on, or the half-made image stays attached under the next.
func TestOnMacOSAVolumeWhoseMakeFailsBusyIsMadeAgain(t *testing.T) {
	t.Parallel()
	busy := func(kind string) error {
		return fmt.Errorf("hdiutil create -fs %s: exit status 1: hdiutil: create failed - Resource busy: %w", kind, imagetest.ErrMakeBusy)
	}
	// volumeOn runs volumeMadeBy on a TB whose Fatal ends only its goroutine, and answers that TB.
	volumeOn := func(t *testing.T, makeImg func(ctx context.Context, kind, img string) error, img, mnt string) *fatals {
		t.Helper()
		f := &fatals{TB: t}
		done := make(chan struct{})
		go func() {
			defer close(done)
			volumeMadeBy(f, makeImg, "APFS", "apfs", img, mnt)
		}()
		<-done
		return f
	}
	t.Run("busy once, half-made", func(t *testing.T) {
		t.Parallel()
		imagetest.Turn(t)
		d := finalTemp(t)
		img, mnt := filepath.Join(d, "again.dmg"), filepath.Join(d, "again")
		// This test's own detach, registered first, so it runs last: a red run leaves no image either.
		t.Cleanup(func() { imagetest.Detach(t, img, mnt, imagetest.Ejects()) })
		// makes counts every make; ownBusy, the makes after the first that hdiutil itself failed busy.
		makes, ownBusy := 0, 0
		halfMadeOnce := func(ctx context.Context, kind, img string) error {
			if makes++; makes > 1 {
				// A listing that fails is wrapped; one that names the image has no error to say.
				switch disk, err := imagetest.Disk(img); {
				case err != nil:
					return fmt.Errorf("make %d: whether the half-made image is still attached, before the image is made again: %w", makes, err)
				case disk != "":
					return fmt.Errorf("make %d: the half-made image is still attached as %q, and want it off before the image is made again", makes, disk)
				}
				err := makeImage(ctx, kind, img)
				if errors.Is(err, imagetest.ErrMakeBusy) {
					ownBusy++
				}
				return err
			}
			if err := makeImage(ctx, kind, img); err != nil {
				return err
			}
			// hdiutil create's own attach, to put the volume on the image, mounts nothing.
			if out, err := exec.CommandContext(ctx, "/usr/bin/hdiutil", "attach", "-nobrowse", "-noautoopen", "-nomount", img).CombinedOutput(); err != nil { //nolint:gosec // G204: hdiutil by its full path, on the test's own folder
				return fmt.Errorf("hdiutil attach -nomount: %w: %s", err, out)
			}
			return busy(kind)
		}
		f := volumeOn(t, halfMadeOnce, img, mnt)
		if !madeAgainOrHeld(f.said, makes, ownBusy) {
			t.Fatalf("volume, its first make failing busy with its image attached, stopped with %q after %d makes, %d of them hdiutil's own busy, and want the volume attached after 2 and those, or no make over an image storagekitd alone holds", f.said, makes, ownBusy)
		}
		for _, fn := range slices.Backward(f.cleanups) {
			fn()
		}
		imagetest.WantOff(t, "after volume's cleanups ran", img)
	})
	t.Run("busy every time", func(t *testing.T) {
		t.Parallel()
		d := finalTemp(t)
		img, mnt := filepath.Join(d, "busy.dmg"), filepath.Join(d, "busy")
		makes := 0
		alwaysBusy := func(_ context.Context, kind, _ string) error {
			makes++
			return busy(kind)
		}
		f := volumeOn(t, alwaysBusy, img, mnt)
		if want := busy("APFS").Error(); !slices.Equal(f.said, []string{want}) || makes != imagetest.MakeTries {
			t.Errorf("volume, every make failing busy, stopped with %q after %d makes, and want it stopped once with %q after %d", f.said, makes, want, imagetest.MakeTries)
		}
		for _, fn := range slices.Backward(f.cleanups) {
			fn()
		}
	})
}
