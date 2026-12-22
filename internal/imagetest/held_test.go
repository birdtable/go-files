package imagetest

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// storagekitd is root's lsof's answer on a hosted runner whose disk storagekitd alone holds, as
// go-files' daily run 49787054821 found it on macos-26-intel: pid 260, root.
func storagekitd() Holder { return Holder{Command: "storagekitd", PID: 260, UID: 0} }

// ownImage is an image path no other pass of a test has: the package remembers each hold it excused
// for the life of the test binary, so under go test -count a fixed path finds the pass before's hold,
// whose line is written already, and the daily run counts to 3 (go-files run 49844290523).
func ownImage(t *testing.T) string {
	t.Helper()
	return filepath.Join(t.TempDir(), "ext.dmg")
}

// On a hosted runner, a disk that nothing mounted from it and storagekitd alone, as root, holds
// past the deadline is no red: the cleanup tries every way it tries for a red, then logs the fixed
// line the nightly's job log counts, which names the image's helper and the run for childtest's
// spare, and keeps the hold for Excused, which answers it for that
// image on that disk alone.
//
// What it costs when this fails: macos-26-intel's daily job is red on every night storagekitd
// holds a new image's raw disk, which no way of hdiutil's can take back (go-files' daily run
// 49787054821); or the hold passes with no line, and nobody can count how often it happens; or a
// cleanup that gives up early passes as excused.
func TestADiskStorageKitdAloneHoldsOnAHostedRunnerIsLoggedByItsFixedLine(t *testing.T) {
	t.Parallel()
	b := newBusy(t, time.Hour)
	b.unmount = time.Second
	b.hosted = true
	b.pid = 4182
	b.holding = []Holder{storagekitd()}
	image := ownImage(t)
	got := &said{TB: t}
	detach(got, b.host(), image, mnt, Ejects())
	if len(got.errs) != 0 {
		t.Fatalf("the test failed with %q, and want no failure", got.errs)
	}
	// The same hold on a developer's Mac, red: the cleanup's tries are the same, only its end differs.
	red := newBusy(t, time.Hour)
	red.unmount = time.Second
	red.holding = []Holder{storagekitd()}
	detach(&said{TB: t}, red.host(), img+"-held-red", mnt, Ejects())
	if len(b.tries) < 11 || !slices.Equal(b.tries, red.tries) {
		t.Errorf("the ways were tried at %v, and want them tried as for a red, at %v", b.tries, red.tries)
	}
	line := "imagetest: held by storagekitd: pid=260 disk=" + disk + " helper=4182 run=" + runMark + " test=" + t.Name()
	if !slices.Equal(b.reported, []string{line}) {
		t.Errorf("the cleanup reported %q for the job log, and want the one line %q", b.reported, line)
	}
	if len(got.logs) != 1 || !strings.Contains(got.logs[0], "held by storagekitd alone (pid 260)") || strings.Count(got.logs[0], "Resource busy") != len(b.tries) {
		t.Errorf("the cleanup logged %q, and want one log that names the holder and all %d tries", got.logs, len(b.tries))
	}
	if b.holdAsks != 1 {
		t.Errorf("root's lsof was asked %d times, and want once", b.holdAsks)
	}
	if !Excused(got, image, disk) || len(got.logs) != 2 || !strings.Contains(got.logs[1], "held by storagekitd alone (pid 260)") {
		t.Errorf("Excused of %s on %s is false or logged %q, and want true, naming its holder", image, disk, got.logs)
	}
	// The job log counts the line once for each hold: nothing the test logs carries it again.
	if strings.Contains(strings.Join(got.logs, "\n"), "imagetest: held by ") {
		t.Errorf("the test's own log carries the fixed line, so a hold is counted twice: %q", got.logs)
	}
	if Excused(got, image, "/dev/disk8") {
		t.Errorf("Excused of %s on another disk is true, and want false", image)
	}
	if Excused(got, img+"-never-held", disk) {
		t.Errorf("Excused of an image no cleanup excused is true, and want false")
	}
}

// A hold's line names the helper as the listing names it at the excuse, read again then, not as it
// was before the ways were tried; one the listing cannot name then is helper=0, which spares none.
// And a hold has one line: a second cleanup of the image, as a test that registers its Detach twice
// has (confine's nested APFS image), finds it excused on that disk already, logs it so, and writes
// no line again. The same image held on another disk than it was excused on is another hold, with
// its own line.
//
// What it costs when this fails: the job log counts one hold twice, and childtest's spare reads two
// lines for one disk; or the line names a helper that has since exited, whose pid another process
// may take, and the spare reads it as the disk's.
func TestAHoldHasOneLineNamingTheHelperTheListingNamesAtTheExcuse(t *testing.T) {
	t.Parallel()
	held := func(helper func(reads int) (int, error)) (*busy, host) {
		b := newBusy(t, time.Hour)
		b.unmount = time.Second
		b.hosted = true
		b.holding = []Holder{storagekitd()}
		h := b.host()
		reads := 0
		h.helper = func() (int, error) {
			reads++
			return helper(reads)
		}
		return b, h
	}
	want := func(helper string) string {
		return "imagetest: held by storagekitd: pid=260 disk=" + disk + " helper=" + helper + " run=" + runMark + " test=" + t.Name()
	}
	for _, c := range []struct {
		name   string
		helper func(reads int) (int, error)
		line   string
	}{
		{"a helper the listing names anew at the excuse", func(reads int) (int, error) { return 4181 + reads, nil }, want("4183")},
		{"a helper the listing names at the excuse alone", func(reads int) (int, error) { return min(reads-1, 1) * 4190, nil }, want("4190")},
		{"no helper the listing names at the excuse", func(reads int) (int, error) { return 4182 * max(2-reads, 0), nil }, want("0")},
		{"a listing that fails at the excuse", func(reads int) (int, error) {
			if reads > 1 {
				return 4182, errors.New("hdiutil info: exit status 1")
			}
			return 4182, nil
		}, want("0")},
	} {
		b, h := held(c.helper)
		got := &said{TB: t}
		image := ownImage(t)
		detach(got, h, image, mnt, Ejects())
		if len(got.errs) != 0 || !slices.Equal(b.reported, []string{c.line}) {
			t.Errorf("%s: failed with %q and reported %q, and want no failure and the one line %q", c.name, got.errs, b.reported, c.line)
		}
	}
	// One line a hold: the image's second cleanup, on the same disk, writes none, and is excused.
	b, h := held(func(int) (int, error) { return 4182, nil })
	image := ownImage(t)
	first, second := &said{TB: t}, &said{TB: t}
	detach(first, h, image, mnt, Ejects())
	detach(second, h, image, mnt, Ejects())
	if len(first.errs)+len(second.errs) != 0 || !slices.Equal(b.reported, []string{want("4182")}) {
		t.Errorf("two cleanups of one held image failed with %q, %q and reported %q, and want the one line %q", first.errs, second.errs, b.reported, want("4182"))
	}
	if len(second.logs) != 1 || !strings.Contains(second.logs[0], "held by storagekitd alone (pid 260), whose line is in the job log") || !Excused(second, image, disk) {
		t.Errorf("the second cleanup logged %q, and want it logged as excused, its line already in the job log", second.logs)
	}
	// An image excused on another disk before, held now on this one: another hold, whose line is written.
	other, oh := held(func(int) (int, error) { return 4182, nil })
	moved := ownImage(t)
	holds.put(moved, heldImage{disk: "/dev/disk8", holder: storagekitd()})
	detach(&said{TB: t}, oh, moved, mnt, Ejects())
	if !slices.Equal(other.reported, []string{want("4182")}) {
		t.Errorf("the image held again on another disk reported %q, and want its own line %q", other.reported, want("4182"))
	}
}

// helperGoneOrHeld fails t unless the process pid, the helper that served the image at img on disk
// before its cleanup, has exited by now, as exited says, or is the helper the line of a hold that
// cleanup excused on that disk names, which serves the disk for as long as storagekitd holds it. A
// wait that fails is red, whatever the hold.
func helperGoneOrHeld(t testing.TB, img, disk string, pid int, exited func(pid int, until time.Time) (bool, error)) {
	t.Helper()
	gone, err := exited(pid, time.Now())
	if err == nil && gone {
		return
	}
	if held, ok := holds.get(img); err == nil && ok && pid > 0 && held.helper == pid && Excused(t, img, disk) {
		return
	}
	t.Errorf("the image's helper, pid %d, is still running once Detach has run (%v), and want it gone, or named by an excused hold of %s on %s", pid, err, img, disk)
}

// Once a cleanup has excused a hold, the checks a test makes after it pass on that hold, and on it
// alone: the image still attached on that disk, and its helper, the one the hold's line names, still
// running. A second cleanup of the image, which writes no line, keeps the helper the first one named.
// Another disk, another image, another process, a line that names no helper, a look or a wait that
// fails, and every hold the cleanup did not excuse stay red.
//
// What it costs when this fails: a test of the image is red on a hosted runner for the hold its
// cleanup had excused, as TestOnMacOSTheWaitWakesWhenTheVolumeIsUnmounted was at v0.32.4's release
// tier, on macos-latest; or an image or a helper that anything else left behind passes.
func TestTheChecksAfterACleanupPassOnItsExcusedHoldAlone(t *testing.T) {
	t.Parallel()
	running := func(int, time.Time) (bool, error) { return false, nil }
	exit := func(int, time.Time) (bool, error) { return true, nil }
	failing := func(int, time.Time) (bool, error) { return false, errors.New("kqueue: too many open files") }
	listing := errors.New("hdiutil info: exit status 1")
	for _, c := range []struct {
		name      string
		set       func(b *busy)
		cleanups  int
		other     bool // the checks ask of another image
		disk      string
		lookErr   error
		pid       int
		exited    func(int, time.Time) (bool, error)
		offRed    bool
		helperRed bool
	}{
		{name: "the excused hold", disk: disk, pid: 4182, exited: running},
		{name: "the excused hold, cleaned up twice", cleanups: 2, disk: disk, pid: 4182, exited: running},
		{name: "the excused hold, its helper gone", disk: disk, pid: 4182, exited: exit},
		{name: "the image off since", disk: "", pid: 4182, exited: exit},
		{name: "another process", disk: disk, pid: 4183, exited: running, helperRed: true},
		{name: "a line that names no helper", set: func(b *busy) { b.pid = 0 }, disk: disk, pid: 4182, exited: running, helperRed: true},
		{name: "no process, and none named", set: func(b *busy) { b.pid = 0 }, disk: disk, pid: 0, exited: running, helperRed: true},
		{name: "another disk", disk: "/dev/disk8", pid: 4182, exited: running, offRed: true, helperRed: true},
		{name: "another image", other: true, disk: disk, pid: 4182, exited: running, offRed: true, helperRed: true},
		{name: "a look and a wait that fail", disk: disk, lookErr: listing, pid: 4182, exited: failing, offRed: true, helperRed: true},
		{name: "a look that fails and names no disk", disk: "", lookErr: listing, pid: 4182, exited: exit, offRed: true},
		{name: "a developer's Mac", set: func(b *busy) { b.hosted = false }, disk: disk, pid: 4182, exited: running, offRed: true, helperRed: true},
		{name: "another holder", set: func(b *busy) { b.holding = []Holder{{Command: "mds", PID: 99}} }, disk: disk, pid: 4182, exited: running, offRed: true, helperRed: true},
		{name: "no holder seen", set: func(b *busy) { b.holding = nil }, disk: disk, pid: 4182, exited: running, offRed: true, helperRed: true},
	} {
		b := newBusy(t, time.Hour)
		b.unmount, b.hosted, b.holding, b.pid = time.Second, true, []Holder{storagekitd()}, 4182
		if c.set != nil {
			c.set(b)
		}
		image := ownImage(t)
		for range max(c.cleanups, 1) {
			detach(&said{TB: t}, b.host(), image, mnt, Ejects())
		}
		if c.other {
			image = ownImage(t)
		}
		off, helper := &said{TB: t}, &said{TB: t}
		wantOff(off, "after its cleanup", image, c.disk, c.lookErr)
		helperGoneOrHeld(helper, image, c.disk, c.pid, c.exited)
		if (len(off.errs) != 0) != c.offRed {
			t.Errorf("%s: the check that the image is off failed with %q, and want it red: %t", c.name, off.errs, c.offRed)
		}
		if (len(helper.errs) != 0) != c.helperRed {
			t.Errorf("%s: the check that the helper is gone failed with %q, and want it red: %t", c.name, helper.errs, c.helperRed)
		}
	}
}

// Every other hold past the deadline stays red, and says why it is not storagekitd's alone: a run
// that is not a GitHub Actions job's, a volume still mounted, root's lsof failing, naming nobody,
// naming storagekitd beside another, storagekitd not as root, or another process as root. Where the
// run is not hosted or a volume is mounted, lsof is not asked at all. None of them is Excused.
//
// What it costs when this fails: a developer's Mac, or a hold of the test's own, or one root's lsof
// could not see, passes as the system's, and a cleanup that leaves an image attached is never red.
func TestEveryOtherHoldAtTheDeadlineIsRedAndSaysWhyItIsNotExcused(t *testing.T) {
	t.Parallel()
	mds := Holder{Command: "mds_stores", PID: 99, UID: 0}
	for _, c := range []struct {
		name      string
		hosted    bool
		mounted   bool
		holding   []Holder
		holdErr   error
		reportErr error
		why       string
		asks      int
	}{
		{"a developer's Mac", false, false, []Holder{storagekitd()}, nil, nil, "GITHUB_ACTIONS is not true", 0},
		{"a volume still mounted", true, true, []Holder{storagekitd()}, nil, nil, "is mounted on or beneath the image's folder", 0},
		{"root's lsof failing", true, false, nil, errors.New("sudo -n lsof: signal: killed"), nil, "root's lsof failed: sudo -n lsof: signal: killed", 1},
		{"root's lsof naming nobody", true, false, nil, nil, nil, "root's lsof names no process", 1},
		{"storagekitd and another", true, false, []Holder{storagekitd(), mds}, nil, nil, "root's lsof names 2 processes", 1},
		{"storagekitd not as root", true, false, []Holder{{Command: "storagekitd", PID: 260, UID: 501}}, nil, nil, "storagekitd not as root", 1},
		{"another process as root", true, false, []Holder{mds}, nil, nil, "not storagekitd", 1},
		{"its line not reported", true, false, []Holder{storagekitd()}, nil, errors.New("GO_FILES_HELD names no file"), "the hold is storagekitd's alone (pid 260), and its line was not reported: GO_FILES_HELD names no file", 1},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			b := newBusy(t, time.Hour)
			if !c.mounted {
				b.unmount = time.Second
			}
			b.hosted, b.holding, b.holdErr, b.reportErr = c.hosted, c.holding, c.holdErr, c.reportErr
			image := img + "-" + c.name
			got := &said{TB: t}
			detach(got, b.host(), image, mnt, Ejects())
			if len(got.errs) != 1 {
				t.Fatalf("the test failed with %q, and want one failure", got.errs)
			}
			for _, part := range []string{"the image's cleanup, not the rule: " + image + " is still attached as " + disk, b.holderOf, "not storagekitd's hold alone: ", c.why} {
				if !strings.Contains(got.errs[0], part) {
					t.Errorf("the red is %q, and want it to say %q", got.errs[0], part)
				}
			}
			if strings.Contains(strings.Join(append(got.logs, got.errs...), "\n"), "imagetest: held by ") {
				t.Errorf("a hold not excused was logged by the fixed line: %q %q", got.logs, got.errs)
			}
			if len(b.reported) != 0 {
				t.Errorf("a hold not excused was reported for the job log: %q", b.reported)
			}
			if b.holdAsks != c.asks {
				t.Errorf("root's lsof was asked %d times, and want %d", b.holdAsks, c.asks)
			}
			if Excused(got, image, disk) {
				t.Errorf("Excused of %s is true, and want false", image)
			}
		})
	}
}

// lsof's field output is read by its p, c and u lines, a file set's lines passed over; one that
// cannot be read whole is an error, so it names nobody it did not name.
//
// What it costs when this fails: storagekitd's open is not seen, and every hold stays red; or a
// second holder, or a uid, read wrong, and a hold that is not storagekitd's alone passes.
func TestLsofsFieldOutputIsReadByProcessAndAnyLineItCannotReadIsAnError(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, out string
		want      []Holder
		err       string
	}{
		{"one process, its file sets", "p260\ncstoragekitd\nu0\nf3\nn/dev/rdisk2\n", []Holder{storagekitd()}, ""},
		{"two processes", "p260\ncstoragekitd\nu0\nf3\np99\ncmds_stores\nu501\nf7\n", []Holder{storagekitd(), {Command: "mds_stores", PID: 99, UID: 501}}, ""},
		{"nothing", "", nil, ""},
		{"a command before any process", "cstoragekitd\np260\nu0\n", nil, "comes before any process"},
		{"a pid that is no number", "pabc\ncstoragekitd\nu0\n", nil, `lsof's line "pabc"`},
		{"a uid that is no number", "p260\ncstoragekitd\nuroot\n", nil, `lsof's line "uroot"`},
		{"a process with no uid", "p260\ncstoragekitd\nf3\n", nil, "no command or no user id"},
		{"a process with no command", "p260\nu0\n", nil, "no command or no user id"},
	} {
		got, err := parseLsof([]byte(c.out))
		switch {
		case c.err == "" && (err != nil || !slices.Equal(got, c.want)):
			t.Errorf("%s: parseLsof = %+v, %v, and want %+v", c.name, got, err, c.want)
		case c.err != "" && (err == nil || !strings.Contains(err.Error(), c.err) || got != nil):
			t.Errorf("%s: parseLsof = %+v, %v, and want an error saying %q", c.name, got, err, c.err)
		}
	}
}

// An excused hold's line is appended to the file GO_FILES_HELD names, a line each, which CI's
// cleanup prints to the job log; a variable that names no file is the error, so the hold is red.
//
// What it costs when this fails: an excused hold writes over the last one's line, and the job log
// counts one hold where there were two; or with no file named, the hold passes and no log says so.
func TestAHoldsLineIsAppendedToTheFileTheVariableNamesAndNoFileIsAnError(t *testing.T) {
	t.Parallel()
	file := filepath.Join(t.TempDir(), "held.log")
	for _, line := range []string{"imagetest: held by storagekitd: pid=260 disk=/dev/disk2 test=A", "imagetest: held by storagekitd: pid=260 disk=/dev/disk3 test=B"} {
		if err := appendHeld(file, line); err != nil {
			t.Fatalf("appendHeld(%q): %v", line, err)
		}
	}
	got, err := os.ReadFile(file)
	if want := "imagetest: held by storagekitd: pid=260 disk=/dev/disk2 test=A\nimagetest: held by storagekitd: pid=260 disk=/dev/disk3 test=B\n"; err != nil || string(got) != want {
		t.Errorf("the file holds %q (%v), and want %q", got, err, want)
	}
	if err := appendHeld("", "imagetest: held by storagekitd: pid=260 disk=/dev/disk2 test=A"); err == nil || !strings.Contains(err.Error(), "GO_FILES_HELD names no file") {
		t.Errorf("appendHeld with no file named = %v, and want an error that GO_FILES_HELD names no file", err)
	}
}

// The log of a cleanup that excused an image is read for the disk it was excused on, as a child's
// output carries it; a cleanup's red, whoever holds the disk, the log of an image that came off, and
// another image's log are not. A cleanup here of the image so read writes no second line for the hold.
//
// What it costs when this fails: trust's two image tests are red on every night storagekitd holds a
// new image's raw disk (go-files' daily run 49787054821); or an image another process holds, or
// nobody does, passes them, and stays attached.
func TestAnExcusedHoldIsReadFromItsCleanupsLogAndNoOtherIs(t *testing.T) {
	t.Parallel()
	heldBy := func() *busy {
		b := newBusy(t, time.Hour)
		b.unmount, b.hosted, b.holding = time.Second, true, []Holder{storagekitd()}
		return b
	}
	cleanup := func(image string, b *busy) string {
		got := &said{TB: t}
		detach(got, b.host(), image, mnt, Ejects())
		return "=== RUN   TestX\n    detach.go:1: " + strings.Join(append(got.logs, got.errs...), "\n    detach.go:1: ") + "\n--- FAIL: TestX\n"
	}
	image := ownImage(t)
	out := cleanup(image, heldBy())
	holds.mu.Lock()
	delete(holds.by, image) // as in the process that reads a child's output
	holds.mu.Unlock()
	if got := HeldIn(t, out, ownImage(t)); got != "" {
		t.Errorf("another image is held on %q by this one's log, and want none", got)
	}
	if got := HeldIn(t, out, image); got != disk || !Excused(t, image, disk) {
		t.Errorf("held on %q, and want %s, excused here too, by the log:\n%s", got, disk, out)
	}
	again := heldBy()
	cleanup(image, again)
	if len(again.reported) != 0 {
		t.Errorf("a cleanup after the log was read reported %q, and want no second line for one hold", again.reported)
	}
	mds := Holder{Command: "mds", PID: 99}
	for _, c := range []struct {
		name string
		set  func(b *busy)
	}{
		{"another process", func(b *busy) { b.holding = []Holder{mds} }},
		{"storagekitd and another", func(b *busy) { b.holding = append(b.holding, mds) }},
		{"no process", func(b *busy) { b.holding = nil }},
		{"a developer's Mac", func(b *busy) { b.hosted = false }},
		{"its volume mounted", func(b *busy) { b.unmount = 0 }},
		{"it came off", func(b *busy) { b.freeOn = 2 }},
	} {
		own, b := ownImage(t), heldBy()
		c.set(b)
		if out := cleanup(own, b); HeldIn(t, out, own) != "" || !strings.Contains(out, own) {
			t.Errorf("%s: read as storagekitd's hold alone, or no log of the image, and want its log, not so read:\n%s", c.name, out)
		}
	}
}
