package imagetest

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/birdtable/go-files/internal/childtest"
	"golang.org/x/sys/unix"
)

// Detach takes the image at img, attached on the folder mnt, off by p, as detach says, and fails t
// if it is still attached at p's deadline. A test registers it as a cleanup before the attach runs,
// so the image comes off however the test ends; it finds the image by its path, so an image whose
// volume was unmounted, or never mounted, comes off too (go-files#41).
func Detach(t testing.TB, img, mnt string, p Plan) {
	t.Helper()
	h, done := system(img, mnt)
	defer func() {
		if err := done(); err != nil {
			t.Errorf("the image's cleanup, not the rule: %v", err)
		}
	}()
	detach(t, h, img, mnt, p)
}

// off takes the image at img, attached on the folder mnt, off by p, and answers once hdiutil's
// listing names it no more, as cleared says, on this Mac.
func off(t testing.TB, img, mnt string, p Plan) error {
	t.Helper()
	h, done := system(img, mnt)
	defer func() {
		if err := done(); err != nil {
			t.Errorf("the image's cleanup, not the rule: %v", err)
		}
	}()
	return cleared(t, h, img, mnt, p)
}

// system is the host of a detach of img on mnt on this Mac, and what ends it. Its wait is a kqueue
// on the mount table (EVFILT_FS), made before anything is asked, so a volume that goes between a
// look and the wait still wakes it. A kqueue the system will not make is the error of the first
// wait, so the detach tries each way once, with no wait, and is red with it, as detach says.
func system(img, mnt string) (host, func() error) {
	w, err := watchMounts()
	wait := w.wait
	if err != nil {
		wait = func(time.Time) (bool, error) { return false, err }
	}
	l := &laps{now: time.Now}
	var disks []string // the whole disks the last listing named for the image
	return host{
		run: func(way []string, disk string) ([]byte, error) {
			return exec.Command(way[0], append(way[1:len(way):len(way)], disk)...).CombinedOutput() //nolint:noctx,gosec // run from cleanups, after the test's context has ended; G204: a way by its full path, on the test's own image
		},
		disk: func() (string, error) {
			defer l.lap("hdiutil info")()
			devs, _, err := entries(img)
			if disks = wholeDisks(devs); err != nil || len(devs) == 0 {
				return "", err
			}
			return devs[0], nil
		},
		mounted: func() ([]string, error) {
			defer l.lap("getfsstat")()
			return mountsBeneath(mnt)
		},
		wait:    wait,
		now:     time.Now,
		holders: func(disk string) string { return holders(l, mnt, disk) },
		helper: func() (int, error) {
			defer l.lap("hdiutil info, for the helper")()
			_, pid, err := attached(img)
			return pid, err
		},
		exited:  exited,
		hosted:  os.Getenv("GITHUB_ACTIONS") == "true", //nolint:forbidigo // cli.config.3: the runner's own mark of a GitHub Actions job: off it, no hold is excused
		holding: func(disk string) ([]Holder, error) { return rootHolders(l, disk) },
		report:  func(line string) error { return appendHeld(os.Getenv(HeldFile), line) }, //nolint:forbidigo // cli.config.3: the one file CI's prepare step names for the job log
		loose:   func() ([]int, error) { return looseBy(childtest.Marked, named) },
		mark:    childtest.RunMark,
		atOnce: func() ([]string, []Holder, string, error) {
			if len(disks) == 0 {
				return nil, nil, "", errors.New("the last listing named no disk of the image")
			}
			out, said, err := rootLsof(l, deviceNodes(disks))
			if err != nil {
				return disks, nil, "", err
			}
			hs, err := parseLsof(out)
			return disks, hs, said, err
		},
		laps: l,
	}, w.close
}

// rootHolders is each process root's lsof names with a device node of disk's disks open, as
// rootHoldersBy reads it, from diskutil's listing and root's lsof. It runs by sudo -n, only once a
// disk is still held at its cleanup's deadline on a hosted runner, read-only. Each command it runs
// is timed in l.
func rootHolders(l *laps, disk string) ([]Holder, error) {
	return rootHoldersBy(disk, func(disk string) ([]string, error) {
		disks, _, err := disksOf(l, disk)
		return disks, err
	}, func(nodes []string) ([]byte, error) {
		out, _, err := rootLsof(l, nodes)
		return out, err
	})
}

// rootLsof is root's lsof's field output (-F pcu) on nodes, by sudo -n, read-only, timed in l. lsof
// exits 1 where one node it was given is open by nobody, so exit 1 is read as an answer; sudo -n
// that would need a password exits 1 too, and prints nothing, which names nobody. What an exit 1
// said on standard error is said, for a log. Any other failure is the error.
func rootLsof(l *laps, nodes []string) (out []byte, said string, err error) {
	defer l.lap("sudo -n lsof")()
	ask := append([]string{"-n", "/usr/sbin/lsof", "-n", "-P", "+c", "0", "-F", "pcu", "--"}, nodes...)
	out, err = exec.Command("/usr/bin/sudo", ask...).Output() //nolint:noctx,gosec,forbidigo // run from cleanups, after the test's context has ended; cli.process.1: the module has no runner; G204: sudo and lsof by their full paths, read-only, on the image's own device nodes
	if err == nil {
		return out, "", nil
	}
	exit := (*exec.ExitError)(nil)
	if !errors.As(err, &exit) || exit.ExitCode() != 1 {
		return nil, "", fmt.Errorf("sudo -n lsof: %w", err)
	}
	return out, string(bytes.TrimSpace(exit.Stderr)), nil
}

// rootHoldersBy is each process ask, root's lsof's field output (-F pcu) on device nodes, names
// with a node of disk's disks open: disk and every disk list, diskutil's listing, names, an APFS
// image's container among them, and their slices, as deviceNodes finds them, read by parseLsof. A
// listing that fails is the error, and lsof is not asked: a holder of the container alone would go
// unseen, and the hold is red.
func rootHoldersBy(disk string, list func(disk string) ([]string, error), ask func(nodes []string) ([]byte, error)) ([]Holder, error) {
	disks, err := list(disk)
	if err != nil {
		return nil, fmt.Errorf("diskutil list %s, so not every disk of the image is known: %w", disk, err)
	}
	out, err := ask(deviceNodes(disks))
	if err != nil {
		return nil, err
	}
	return parseLsof(out)
}

// mounts is a kqueue that wakes on every change to the mount table, or -1 when there is none.
type mounts struct{ kq int }

// watchMounts makes a kqueue that wakes on every change to the mount table: a volume mounted,
// unmounted or gone. Every process may make one; no disk daemon is asked.
func watchMounts() (mounts, error) {
	kq, err := unix.Kqueue()
	if err != nil {
		return mounts{kq: -1}, fmt.Errorf("kqueue: %w", err)
	}
	var ev unix.Kevent_t
	unix.SetKevent(&ev, 0, unix.EVFILT_FS, unix.EV_ADD|unix.EV_CLEAR)
	if _, err := unix.Kevent(kq, []unix.Kevent_t{ev}, nil, nil); err != nil {
		return mounts{kq: -1}, errors.Join(fmt.Errorf("kevent, adding EVFILT_FS: %w", err), unix.Close(kq))
	}
	return mounts{kq: kq}, nil
}

// wait returns when the mount table has changed since the last wait, or at until, whichever comes
// first, and says whether it changed. An interrupted wait counts as a change: the caller looks
// again, and waits again if nothing went.
func (m mounts) wait(until time.Time) (bool, error) {
	d := time.Until(until)
	if d <= 0 {
		return false, nil
	}
	ts := unix.NsecToTimespec(d.Nanoseconds())
	var got [8]unix.Kevent_t
	n, err := unix.Kevent(m.kq, nil, got[:], &ts)
	switch {
	case errors.Is(err, unix.EINTR):
		return true, nil
	case err != nil:
		return false, fmt.Errorf("kevent, waiting on the mount table: %w", err)
	}
	return n > 0, nil
}

// close lets the kqueue go, if there is one.
func (m mounts) close() error {
	if m.kq < 0 {
		return nil
	}
	if err := unix.Close(m.kq); err != nil {
		return fmt.Errorf("closing the kqueue on the mount table: %w", err)
	}
	return nil
}

// exited waits until the process pid has exited, or until, whichever comes first, and says
// whether it has. It waits on a kqueue for the process's exit (EVFILT_PROC, NOTE_EXIT), which a
// process may make on any of its own account's, as the image's helper is: hdiutil attach started
// it. A process already gone when the wait begins has exited.
func exited(pid int, until time.Time) (bool, error) {
	kq, err := unix.Kqueue()
	if err != nil {
		return false, fmt.Errorf("kqueue: %w", err)
	}
	defer unix.Close(kq) //nolint:errcheck // a kqueue made here and read only here; nothing is lost with it
	var ev unix.Kevent_t
	unix.SetKevent(&ev, pid, unix.EVFILT_PROC, unix.EV_ADD|unix.EV_ONESHOT)
	ev.Fflags = unix.NOTE_EXIT
	switch _, err := unix.Kevent(kq, []unix.Kevent_t{ev}, nil, nil); {
	case errors.Is(err, unix.ESRCH):
		return true, nil
	case err != nil:
		return false, fmt.Errorf("kevent, adding EVFILT_PROC for pid %d: %w", pid, err)
	}
	for {
		d := time.Until(until)
		if d <= 0 {
			return false, nil
		}
		ts := unix.NsecToTimespec(d.Nanoseconds())
		var got [1]unix.Kevent_t
		n, err := unix.Kevent(kq, nil, got[:], &ts)
		switch {
		case errors.Is(err, unix.EINTR):
			// Interrupted: the process is waited for again, until until.
		case err != nil:
			return false, fmt.Errorf("kevent, waiting on pid %d: %w", pid, err)
		case n > 0:
			return true, nil
		}
	}
}

// mountsBeneath is every mount point on or beneath mnt that getfsstat lists, the deepest first.
func mountsBeneath(mnt string) ([]string, error) {
	all, err := fsstat()
	if err != nil {
		return nil, err
	}
	var on []string
	for _, m := range all {
		if at := unix.ByteSliceToString(m.Mntonname[:]); at == mnt || strings.HasPrefix(at, mnt+"/") {
			on = append(on, at)
		}
	}
	slices.SortFunc(on, func(a, b string) int { return len(b) - len(a) })
	return on, nil
}

// fsstat is every mount getfsstat lists.
func fsstat() ([]unix.Statfs_t, error) {
	n, err := unix.Getfsstat(nil, unix.MNT_NOWAIT)
	if err != nil {
		return nil, fmt.Errorf("getfsstat: %w", err)
	}
	all := make([]unix.Statfs_t, n)
	if n, err = unix.Getfsstat(all, unix.MNT_NOWAIT); err != nil {
		return nil, fmt.Errorf("getfsstat: %w", err)
	}
	return all[:n], nil
}

// holders is what holds the image whose disk is disk ("" where none is known), attached on mnt,
// for a red. Something mounted on or beneath mnt is named with what lsof says this account has
// open on it; lsof is asked on no bare folder, as it would list the volume the folder is on.
// Where nothing is mounted there, the image's disks are looked at: the disk, and each disk
// diskutil lists from it (an APFS image's container, a disk of its own). It names a volume
// mounted from one of them anywhere, and what has a device node of one open, as lsof and fuser
// say, as this account and as root by sudo -n. sudo -n asks for no password and fails where it
// would need one; a hosted runner's needs none, so the red names a holder of the system's, which
// this account cannot see (go-files daily run 49419263104 named none). Root's lsof and fuser are
// read-only and run only for a red; where a sudo ticket is still cached they run as root without
// asking, and on a hosted runner what they print (each holder's command, pid, user and node) goes
// into the job's log, which a public repository's readers can see. Each command it runs is timed in l.
func holders(l *laps, mnt, disk string) string {
	on, err := mountsBeneath(mnt)
	if err != nil {
		return err.Error()
	}
	var b strings.Builder
	if len(on) > 0 {
		for _, at := range on {
			ended := l.lap("lsof +f")
			out, err := exec.Command("/usr/sbin/lsof", "-n", "-P", "+f", "--", at).CombinedOutput() //nolint:noctx,gosec,forbidigo // run from cleanups, after the test's context has ended; cli.process.1: the module has no runner; G204: lsof by its full path, on the test's own mount point
			ended()
			fmt.Fprintf(&b, "lsof +f -- %s (%v):\n%s", at, err, out)
		}
		return b.String()
	}
	b.WriteString("nothing is mounted there")
	if disk == "" {
		return b.String()
	}
	disks, listing, lerr := disksOf(l, disk)
	fmt.Fprintf(&b, "; diskutil list %s (%v):\n%s", disk, lerr, listing)
	from, err := mountsFrom(disks)
	fmt.Fprintf(&b, "mounted from %s anywhere: %q (%v)\n", strings.Join(disks, ", "), from, err)
	nodes := deviceNodes(disks)
	for _, ask := range [][]string{
		append([]string{"/usr/sbin/lsof", "-n", "-P", "--"}, nodes...),
		append([]string{"/usr/bin/sudo", "-n", "/usr/sbin/lsof", "-n", "-P", "--"}, nodes...),
		append([]string{"/usr/bin/sudo", "-n", "/usr/bin/fuser"}, nodes...),
	} {
		ended := l.lap("the red's " + strings.Join(ask[:len(ask)-len(nodes)], " "))
		out, err := exec.Command(ask[0], ask[1:]...).CombinedOutput() //nolint:noctx,gosec,forbidigo // run from cleanups, after the test's context has ended; cli.process.1: the module has no runner; G204: sudo, lsof and fuser by their full paths, read-only, on the image's own device nodes
		ended()
		fmt.Fprintf(&b, "%s (%v):\n%s", strings.Join(ask, " "), err, out)
	}
	return b.String()
}

// disksOf is disk and each disk diskutil's listing of it names, an APFS image's container among
// them, by their device paths, and the listing, for a red. A listing that fails is named in it,
// disk alone is answered, and the failure is the error. It is timed in l.
func disksOf(l *laps, disk string) ([]string, string, error) {
	ended := l.lap("diskutil list")
	out, err := exec.Command("/usr/sbin/diskutil", "list", disk).CombinedOutput() //nolint:noctx,gosec,forbidigo // run from cleanups, after the test's context has ended; cli.process.1: the module has no runner; G204: diskutil by its full path, on the image's own disk
	ended()
	disks := []string{disk}
	if err != nil {
		return disks, fmt.Sprintf("%v: %s", err, out), fmt.Errorf("%w: %s", err, bytes.TrimSpace(out))
	}
	for _, m := range wholeDisk.FindAllString(string(out), -1) {
		if d := "/dev/" + m; !slices.Contains(disks, d) {
			disks = append(disks, d)
		}
	}
	return disks, string(out), nil
}

// wholeDisk is a whole disk's name in diskutil's listing: disk and its number, no slice.
var wholeDisk = regexp.MustCompile(`\bdisk[0-9]+\b`)

// mountsFrom is every mount point getfsstat lists whose volume is mounted from one of disks, by
// their device paths, or from a slice of one.
func mountsFrom(disks []string) ([]string, error) {
	all, err := fsstat()
	if err != nil {
		return nil, err
	}
	var from []string
	for _, m := range all {
		dev := unix.ByteSliceToString(m.Mntfromname[:])
		for _, d := range disks {
			if dev == d || strings.HasPrefix(dev, d+"s") {
				from = append(from, unix.ByteSliceToString(m.Mntonname[:]))
			}
		}
	}
	return from, nil
}

// deviceNodes is every device node of disks, by their device paths: each disk's block and raw
// node, and each of its slices', as /dev lists them.
func deviceNodes(disks []string) []string {
	var nodes []string
	for _, d := range disks {
		raw := "/dev/r" + strings.TrimPrefix(d, "/dev/")
		for _, n := range []string{d, raw} {
			nodes = append(nodes, n)
			if parts, err := filepath.Glob(n + "s*"); err == nil { // a pattern of digits and a star, which is never malformed
				nodes = append(nodes, parts...)
			}
		}
	}
	return nodes
}

// Disk is the disk hdiutil info names first for the image attached from img, its own, or "" when
// it names no image from img. An image it names with no disk yet is an error matching errNoDisk.
func Disk(img string) (string, error) {
	disk, _, err := attached(img)
	return disk, err
}

// WantOff fails t unless the image at img is off, or is still attached by a hold its cleanup in this
// test binary excused as storagekitd's alone, as Excused says; when starts the red, and says what
// has run. It is the one check a test makes that its image came off, so none is red on a hold its
// cleanup excused.
func WantOff(t testing.TB, when, img string) {
	t.Helper()
	disk, err := Disk(img)
	wantOff(t, when, img, disk, err)
}

// attached is Disk's disk, the first of entries' devices, and its process id.
func attached(img string) (string, int, error) {
	devs, pid, err := entries(img)
	if len(devs) == 0 {
		return "", pid, err
	}
	return devs[0], pid, err
}

// deviceDisk is the whole disk a device's path begins with, its own or its slice's.
var deviceDisk = regexp.MustCompile(`^/dev/disk[0-9]+`)

// wholeDisks is each whole disk of devs, once, in their order: an image's own, and an APFS image's
// container beside it.
func wholeDisks(devs []string) []string {
	var disks []string
	for _, dev := range devs {
		if d := deviceDisk.FindString(dev); d != "" && !slices.Contains(disks, d) {
			disks = append(disks, d)
		}
	}
	return disks
}

// entries is each device hdiutil info names for the image attached from img, its own disk first,
// none where it names no image from img, and the process id it names for that image, its hdid-pid
// ("process ID" in its text): the image's diskimages-helper, or 0 where it names none.
// A pid that is not a number is an error, and so is an image named with no device yet, errNoDisk.
func entries(img string) ([]string, int, error) {
	images, err := info()
	if err != nil {
		return nil, 0, err
	}
	for _, image := range images.Items {
		if path, _ := image.get("image-path"); path.Text != img {
			continue
		}
		pid := 0
		if v, ok := image.get("hdid-pid"); ok {
			if pid, err = strconv.Atoi(strings.TrimSpace(v.Text)); err != nil {
				return nil, 0, fmt.Errorf("hdiutil info names the image %s with the hdid-pid %q: %w", img, v.Text, err)
			}
		}
		entities, _ := image.get("system-entities")
		var devs []string
		for _, e := range entities.Items {
			if dev, ok := e.get("dev-entry"); ok && dev.Text != "" {
				devs = append(devs, dev.Text)
			}
		}
		if len(devs) == 0 {
			return nil, pid, fmt.Errorf("hdiutil info names the image %s attached: %w", img, errNoDisk)
		}
		return devs, pid, nil
	}
	return nil, 0, nil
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

// helperName is the name of the executable hdiutil starts for each image it attaches, its
// create -fs's own attach too.
const helperName = "diskimages-helper"

// looseBy is the process id of each diskimages-helper the run started, as marked lists them by
// name, that the listing, as named reads it, names for no image attached: one whose image is off,
// or one a make's own attach started. They are read before the listing, so the helper of an image
// attached between the two is named by it, and not taken for loose. Either one failing is the error.
func looseBy(marked func(name string) ([]int, error), named func() ([]int, error)) ([]int, error) {
	pids, err := marked(helperName)
	if err != nil || len(pids) == 0 {
		return nil, err
	}
	in, err := named()
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(pids, func(p int) bool { return slices.Contains(in, p) }), nil
}

// named is the hdid-pid hdiutil info names for each image attached, the image's diskimages-helper;
// one that is not a number is an error.
func named() ([]int, error) {
	images, err := info()
	if err != nil {
		return nil, err
	}
	var pids []int
	for _, image := range images.Items {
		if v, ok := image.get("hdid-pid"); ok {
			pid, err := strconv.Atoi(strings.TrimSpace(v.Text))
			if err != nil {
				return nil, fmt.Errorf("hdiutil info names an image with the hdid-pid %q: %w", v.Text, err)
			}
			pids = append(pids, pid)
		}
	}
	return pids, nil
}

// info is hdiutil info's list of the images attached, each image's plist dictionary.
func info() (plist, error) {
	out, err := exec.Command("/usr/bin/hdiutil", "info", "-plist").Output() //nolint:noctx,forbidigo // run from cleanups too, after the test's context has ended; cli.process.1: the module has no runner
	if err != nil {
		return plist{}, fmt.Errorf("hdiutil info: %w", err)
	}
	var doc plist
	if err := xml.Unmarshal(out, &doc); err != nil || len(doc.Items) != 1 {
		return plist{}, fmt.Errorf("hdiutil info -plist is not one plist: %w", err)
	}
	images, _ := doc.Items[0].get("images")
	return images, nil
}
