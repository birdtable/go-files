package imagetest

import (
	"errors"
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/birdtable/go-files/internal/childtest"
)

// Holder is a process with a device node of an image's disks open, as root's lsof names it: its
// command, its process id and the user id it runs as.
type Holder struct {
	Command string
	PID     int
	UID     int
}

// cleanupOf starts the log of a hold detach excused, before the image's path, as it does each line
// detach logs or fails with.
const cleanupOf = "the image's cleanup, not the rule: "

// storageKit is the command storagekitd, the system's StorageKit daemon, runs as.
const storageKit = "storagekitd"

// excused is the one holder of the image's disk disk when the hold is storagekitd's alone, and nil
// for the error; otherwise why it is not, and the hold is red. It is storagekitd's alone only when
// all of these hold: the run is a GitHub Actions job's (h.hosted), so a developer's Mac stays
// strict; the mount table was read, on and merr, and nothing is mounted on or beneath the image's
// folder, so the disk alone is held; and root's lsof on the disk's device nodes names one process,
// storagekitd, run as root, as soleHolder says. Nothing is asked of lsof where the run is not
// hosted or a volume is mounted.
func excused(h host, disk string, on []string, merr error) (Holder, error) {
	switch {
	case !h.hosted:
		return Holder{}, errors.New("GITHUB_ACTIONS is not true, so no hold is excused")
	case merr != nil:
		return Holder{}, fmt.Errorf("the mount table was not read: %w", merr)
	case len(on) > 0:
		return Holder{}, fmt.Errorf("%q is mounted on or beneath the image's folder", on)
	}
	hs, err := h.holding(disk)
	return soleHolder(hs, err)
}

// soleHolder is the one process of hs, root's lsof's, when it is storagekitd run as root, user id
// 0, and nil for the error. A lsof that failed, err, or that names nobody, two or more, or one of
// another command or user id, is the error, which says which.
func soleHolder(hs []Holder, err error) (Holder, error) {
	switch {
	case err != nil:
		return Holder{}, fmt.Errorf("root's lsof failed: %w", err)
	case len(hs) == 0:
		return Holder{}, errors.New("root's lsof names no process")
	case len(hs) > 1:
		return Holder{}, fmt.Errorf("root's lsof names %d processes, %+v, and storagekitd is excused only alone", len(hs), hs)
	case hs[0].Command != storageKit:
		return Holder{}, fmt.Errorf("root's lsof names %+v, not %s", hs[0], storageKit)
	case hs[0].UID != 0:
		return Holder{}, fmt.Errorf("root's lsof names %+v, %s not as root", hs[0], storageKit)
	}
	return hs[0], nil
}

// heldLine is the fixed line a hold that is storagekitd's alone is reported by, once, for the job
// log, which counts it by grep -c 'imagetest: held by storagekitd: ' (childtest.HeldPrefix): the
// holder's pid, the disk, the pid of the image's diskimages-helper as the listing named it for the
// disk before any way ran (0 where none was read), the run's mark (childtest.RunMark) and the test.
// childtest spares that helper, and that one alone, where it outlives the run on a hosted runner,
// as the line names it for the disk. A passing test's own log reaches no job log in CI, so the
// line goes by h.report, and nothing else this package logs begins with it.
func heldLine(h Holder, disk string, helper int, run, test string) string {
	return fmt.Sprintf("%spid=%d disk=%s helper=%d run=%s test=%s", childtest.HeldPrefix, h.PID, disk, helper, run, test)
}

// HeldFile is the environment variable that names the file an excused hold's fixed line is
// appended to, which go-files' CI cleanup step prints to the job log. prepare.sh sets it on macOS.
const HeldFile = childtest.HeldFile

// appendHeld appends line to the file the environment's GO_FILES_HELD, env, names. An unset
// variable or a write that fails is the error, and the hold it reports is red: its line would reach
// no job log.
func appendHeld(env, line string) error {
	if env == "" {
		return fmt.Errorf("%s names no file, so the line would reach no job log", HeldFile)
	}
	f, err := os.OpenFile(env, os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0o600) //nolint:gosec // G304: the file the CI's own prepare step names, appended to
	if err != nil {
		return fmt.Errorf("%s: %w", HeldFile, err)
	}
	_, err = f.WriteString(line + "\n")
	return errors.Join(err, f.Close())
}

// parseLsof is each process lsof's field output (-F pcu) names: a process's set begins at its p
// line, its pid, and its c and u lines are its command and its user id. Every other line, a file
// set's, is passed over. A c or u line before any p, a number that does not parse, or a process
// with no command or no user id, is an error.
func parseLsof(out []byte) ([]Holder, error) {
	var hs []Holder
	var named, owned []bool
	for line := range strings.Lines(string(out)) {
		line = strings.TrimSuffix(line, "\n")
		if line == "" {
			continue
		}
		field, value := line[0], line[1:]
		if (field == 'c' || field == 'u') && len(hs) == 0 {
			return nil, fmt.Errorf("lsof's line %q comes before any process", line)
		}
		var err error
		switch field {
		case 'p':
			var pid int
			if pid, err = strconv.Atoi(value); err == nil {
				hs = append(hs, Holder{PID: pid})
				named, owned = append(named, false), append(owned, false)
			}
		case 'c':
			hs[len(hs)-1].Command, named[len(hs)-1] = value, true
		case 'u':
			hs[len(hs)-1].UID, err = strconv.Atoi(value)
			owned[len(hs)-1] = true
		}
		if err != nil {
			return nil, fmt.Errorf("lsof's line %q: %w", line, err)
		}
	}
	for i, h := range hs {
		if !named[i] || !owned[i] {
			return nil, fmt.Errorf("lsof names the process %d with no command or no user id", h.PID)
		}
	}
	return hs, nil
}

// holds is each hold excused as storagekitd's alone in this test binary, by the image's path.
var holds = heldImages{by: map[string]heldImage{}} //nolint:gochecknoglobals // a cleanup's detach writes it and a test's later check reads it, in another package's test; the test binary's one record of the holds it excused

// heldImage is an excused hold's disk, its holder, and the image's helper as the hold's line names
// it, 0 where it names none.
type heldImage struct {
	disk   string
	holder Holder
	helper int
}

// heldImages is the excused holds by image path, which parallel tests' cleanups write.
type heldImages struct {
	mu sync.Mutex
	by map[string]heldImage
}

func (m *heldImages) put(img string, held heldImage) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.by[img] = held
}

func (m *heldImages) get(img string) (heldImage, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	got, ok := m.by[img]
	return got, ok
}

// Excused says that the image at img, found still attached as disk once its cleanups have run, is
// a hold a cleanup's detach in this test binary excused as storagekitd's alone, on that same disk,
// and says so to t. The hold's fixed line was written once, by the first cleanup that excused it
// on that disk, for the job log, and is not written again by a later cleanup of the image or here,
// so a count of the lines counts each hold once. A test that checks its
// image is off asks it before it fails. Any other image still attached, or this one on another disk,
// is not excused, and the test fails as it would have.
func Excused(t testing.TB, img, disk string) bool {
	t.Helper()
	got, ok := holds.get(img)
	if !ok || got.disk != disk {
		return false
	}
	t.Logf("%s is still attached as %s, as its cleanup found it, held by %s alone (pid %d), and its line is in the job log", img, disk, storageKit, got.holder.PID)
	return true
}

// ErrHeld is an image storagekitd alone still holds, its hold excused, where the caller needs the
// image off to go on: MadeAgain makes none over it.
var ErrHeld = errors.New("its cleanup excused it as held by storagekitd alone")

// wantOff fails t unless the image at img, found attached as disk, or not listed, "", by a look
// whose error is err, is off, or is a hold its cleanup excused, as Excused says. when starts the
// red, and says what has run.
func wantOff(t testing.TB, when, img, disk string, err error) {
	t.Helper()
	if err != nil || disk != "" && !Excused(t, img, disk) {
		t.Errorf("%s, %s is still attached as %q (%v), and want no image attached", when, img, disk, err)
	}
}

// HeldIn is the disk a cleanup's detach excused the image at img on, as storagekitd's hold alone,
// read from said, what that detach logged, and "" where said has no such log: the image came off, or
// was left attached by any other hold, or by none seen, which is a red. It is for a test that judges
// a cleanup by its log, or one whose cleanup ran in another process, which Excused knows nothing of.
// The hold is kept as this test binary's own, so a later cleanup of the image on that disk writes no
// second line for it, and is said to t.
func HeldIn(t testing.TB, said, img string) string {
	t.Helper()
	m := regexp.MustCompile(regexp.QuoteMeta(cleanupOf+img+" is still attached as ") + `(/dev/disk\d+) \S+ after it was first tried, held by ` + storageKit + ` alone \(pid (\d+)\), whose line is in the job log, `).FindStringSubmatch(said)
	if m == nil {
		return ""
	}
	pid, err := strconv.Atoi(m[2])
	if err != nil {
		return ""
	}
	holds.put(img, heldImage{disk: m[1], holder: Holder{Command: storageKit, PID: pid}})
	t.Logf("%s was left attached as %s by its cleanup, held by %s alone (pid %d), and its line is in the job log", img, m[1], storageKit, pid)
	return m[1]
}
