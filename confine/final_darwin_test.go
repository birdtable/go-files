package confine

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec" //nolint:depguard // cli.process.1: the test makes and attaches an HFS+ disk image with hdiutil; the module has no runner
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"golang.org/x/sys/unix"
)

// finalFoldersOnly is whether Final answers only a folder here, and refuses a file: macOS does, as F_GETPATH answers the name of a file looked at last.
const finalFoldersOnly = true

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
// taken off when the test ends, however the test ends: the cleanup is registered before the attach
// runs and finds the image by its path, as trust's tests do (go-files#41). As cleanups run last
// registered first, a volume attached beneath another comes off before it; and before an image is
// ejected, every volume still mounted on or beneath mnt is unmounted, the deepest first, as one
// mounted beneath holds the outer busy even to a forced detach. hdiutil is on every Mac, so
// nothing here skips: a Mac that cannot make or attach one fails the test.
func volume(t *testing.T, kind, want, img, mnt string) {
	t.Helper()
	if err := makeImage(t.Context(), kind, img); err != nil {
		t.Fatal(err)
	}
	attach(t, want, img, mnt)
}

// makeImage makes the 20 MB disk image img of the file system kind with hdiutil, which takes some
// 6 s on a quiet Mac whatever the kind, so a test that needs two makes the second while it uses
// the first.
func makeImage(ctx context.Context, kind, img string) error {
	if out, err := exec.CommandContext(ctx, "/usr/bin/hdiutil", "create", "-fs", kind, "-size", "20m", "-volname", "final", img).CombinedOutput(); err != nil { //nolint:gosec // G204: hdiutil by its full path, on the test's own folder
		return fmt.Errorf("hdiutil create -fs %s: %w: %s", kind, err, out)
	}
	return nil
}

// attach is volume's attach of img, made, on mnt, a folder it makes, and its cleanup.
func attach(t *testing.T, want, img, mnt string) {
	t.Helper()
	if err := os.Mkdir(mnt, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		unmountBeneath(t, mnt)
		detach(t, img, ejects())
		if disk, err := imageDisk(img); err == nil && disk != "" {
			holders(t, mnt)
		}
	})
	if out, err := exec.CommandContext(t.Context(), "/usr/bin/hdiutil", "attach", "-nobrowse", "-mountpoint", mnt, img).CombinedOutput(); err != nil { //nolint:gosec // G204: hdiutil by its full path, on the test's own folder
		t.Fatalf("hdiutil attach: %v: %s", err, out)
	}
	var st unix.Statfs_t
	if err := unix.Statfs(mnt, &st); err != nil || unix.ByteSliceToString(st.Fstypename[:]) != want || unix.ByteSliceToString(st.Mntonname[:]) != mnt {
		t.Fatalf("the image on %s: type %q on %q, %v, and want %s mounted on it", mnt, unix.ByteSliceToString(st.Fstypename[:]), unix.ByteSliceToString(st.Mntonname[:]), err, want)
	}
}

// mountsBeneath is every mount point on or beneath mnt that getfsstat lists, the deepest first.
func mountsBeneath(mnt string) ([]string, error) {
	n, err := unix.Getfsstat(nil, unix.MNT_NOWAIT)
	if err != nil {
		return nil, fmt.Errorf("getfsstat: %w", err)
	}
	all := make([]unix.Statfs_t, n)
	if n, err = unix.Getfsstat(all, unix.MNT_NOWAIT); err != nil {
		return nil, fmt.Errorf("getfsstat: %w", err)
	}
	var on []string
	for _, m := range all[:n] {
		if at := unix.ByteSliceToString(m.Mntonname[:]); at == mnt || strings.HasPrefix(at, mnt+"/") {
			on = append(on, at)
		}
	}
	slices.SortFunc(on, func(a, b string) int { return len(b) - len(a) })
	return on, nil
}

// unmountTries is how many rounds unmountBeneath makes. Each round is one forced unmount per
// volume still listed, each a round trip to the system's disk daemon, with no wait between.
const unmountTries = 5

// unmountBeneath unmounts every volume on or beneath mnt, the deepest first, each by its mount
// point with diskutil's forced unmount, and makes another round while getfsstat still lists one,
// up to unmountTries rounds: an APFS volume may stay mounted a moment after its image is ejected,
// and a volume mounted beneath another holds the outer image busy even to hdiutil's forced detach
// ("Resource busy", as on main on 28 Nov). Failed unmounts are logged, not failed: detach, next,
// fails the test if the image stays attached.
func unmountBeneath(t testing.TB, mnt string) {
	t.Helper()
	for range unmountTries {
		on, err := mountsBeneath(mnt)
		if err != nil || len(on) == 0 {
			if err != nil {
				t.Logf("the image's cleanup, not the rule: %v", err)
			}
			return
		}
		for _, at := range on {
			if out, err := exec.Command("/usr/sbin/diskutil", "unmount", "force", at).CombinedOutput(); err != nil { //nolint:noctx,gosec // the test's context has ended by its cleanup; G204: diskutil by its full path, on the test's own mount point
				t.Logf("the image's cleanup, not the rule: diskutil unmount force %s: %v: %s", at, err, bytes.TrimSpace(out))
			}
		}
	}
}

// holders logs, for an image its cleanup could not take off, every volume still mounted on or
// beneath mnt, as getfsstat lists them, and what lsof says this account has open there, so a red
// run names what held the image.
func holders(t testing.TB, mnt string) {
	t.Helper()
	on, err := mountsBeneath(mnt)
	out, lerr := exec.Command("/usr/sbin/lsof", "-n", "-P", "+f", "--", mnt).CombinedOutput() //nolint:noctx,gosec // the test's context has ended by its cleanup; G204: lsof by its full path, on the test's own folder
	t.Logf("the image's cleanup, not the rule: mounted on or beneath %s: %q (%v); lsof of it (%v):\n%s", mnt, on, err, lerr, out)
}

// ejects are the ways tried, in order, to take an image off, as trust's tests try them: diskutil's
// forced eject, three times, as it fails once in a while on a busy Mac ("Resource busy") and
// passes on the next try, and last hdiutil's forced detach, which goes to the image's device by
// another road and takes it off even when busy. There is no wait between tries: each one is a
// round trip to the system's disk daemon.
func ejects() [][]string {
	return [][]string{
		{"/usr/sbin/diskutil", "eject", "force"},
		{"/usr/sbin/diskutil", "eject", "force"},
		{"/usr/sbin/diskutil", "eject", "force"},
		{"/usr/bin/hdiutil", "detach", "-force"},
	}
}

// detach takes the image at img off by the first of ways that does, each given the image's own
// disk last, as hdiutil names it; it is trust's tests' detach. A way that passes and leaves the
// image attached counts as failed, and the next is tried. Tries that failed before the image came
// off are logged, not failed: the rule was judged before the cleanup. When the image is still
// attached after every way, the test fails, and says it is the image's cleanup, not the rule. An
// image not attached is left as it is.
func detach(t testing.TB, img string, ways [][]string) {
	t.Helper()
	disk, err := imageDisk(img)
	var failed []string
	for _, way := range ways {
		if err != nil || disk == "" {
			break
		}
		out, runErr := exec.Command(way[0], append(way[1:len(way):len(way)], disk)...).CombinedOutput() //nolint:noctx,gosec // the test's context has ended by its cleanup; G204: diskutil and hdiutil by their full paths, on the test's own image
		was := disk
		if disk, err = imageDisk(img); err == nil && disk == "" {
			if len(failed) > 0 {
				t.Logf("the image's cleanup, not the rule: %s came off by %s after %d tries failed:\n%s", img, strings.Join(way, " "), len(failed), strings.Join(failed, "\n"))
			}
			return
		}
		if runErr == nil {
			runErr = errors.New("it passed, and the image is still attached")
		}
		failed = append(failed, fmt.Sprintf("%s %s: %v: %s", strings.Join(way, " "), was, runErr, bytes.TrimSpace(out)))
	}
	switch {
	case err != nil:
		t.Errorf("the image's cleanup, not the rule: %v", err)
	case disk != "":
		t.Errorf("the image's cleanup, not the rule: %s is still attached as %s, and every way to take it off failed:\n%s", img, disk, strings.Join(failed, "\n"))
	}
}

// imageDisk is the disk hdiutil info names first for the image attached from img, its own, or ""
// when no image from img is attached.
func imageDisk(img string) (string, error) {
	out, err := exec.Command("/usr/bin/hdiutil", "info", "-plist").Output() //nolint:noctx // run from cleanups too, after the test's context has ended
	if err != nil {
		return "", fmt.Errorf("hdiutil info: %w", err)
	}
	var doc plist
	if err := xml.Unmarshal(out, &doc); err != nil || len(doc.Items) != 1 {
		return "", fmt.Errorf("hdiutil info -plist is not one plist: %w", err)
	}
	images, _ := doc.Items[0].get("images")
	for _, image := range images.Items {
		if path, _ := image.get("image-path"); path.Text != img {
			continue
		}
		entities, _ := image.get("system-entities")
		for _, e := range entities.Items {
			if dev, ok := e.get("dev-entry"); ok && dev.Text != "" {
				return dev.Text, nil
			}
		}
		return "", fmt.Errorf("hdiutil info names the image %s attached, with no disk", img)
	}
	return "", nil
}

// plist is a node of a property list as hdiutil writes one: an element, its text, and its children.
type plist struct {
	XMLName xml.Name
	Text    string  `xml:",chardata"`
	Items   []plist `xml:",any"`
}

// get is the value after the key named in the dict p, and whether it is there.
func (p plist) get(key string) (plist, bool) {
	for i := 0; i+1 < len(p.Items); i += 2 {
		if p.Items[i].XMLName.Local == "key" && p.Items[i].Text == key {
			return p.Items[i+1], true
		}
	}
	return plist{}, false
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
			if disk, err := imageDisk(img); disk != "" || err != nil {
				t.Errorf("after the test that attached it ended, %s is still attached as %q (%v), and want no image attached", img, disk, err)
			}
		}
	})
	t.Run("nested", func(t *testing.T) {
		t.Parallel()
		// The APFS image is made while the HFS+ one is made and used; a cleanup waits for it, so
		// a test that stops early leaves no hdiutil writing in its folder. Its detach is registered
		// first, to run after that wait: a test that stops before the image's own attach cancels
		// hdiutil create, which may leave the half-made image attached, and this takes it off.
		t.Cleanup(func() { detach(t, inner, ejects()) })
		var made sync.WaitGroup
		var madeErr error
		made.Go(func() { madeErr = makeImage(t.Context(), "APFS", inner) })
		t.Cleanup(made.Wait)
		mnt, x, y := hfsLinked(t, d)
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
		apfs := filepath.Join(x, "m")
		attach(t, "apfs", inner, apfs)
		beneath := filepath.Join(apfs, "file")
		if err := os.WriteFile(beneath, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		finalRefusedWhileLooked(t, beneath, y)
		finalRefusedWhileLooked(t, apfs, y)

		stuck := &said{TB: t}
		detach(stuck, inner, [][]string{{"/usr/bin/false"}})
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
	refused := finalRace(t, fifo, func() bool {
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
