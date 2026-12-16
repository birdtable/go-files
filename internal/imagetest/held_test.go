package imagetest

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"
)

// storagekitd is root's lsof's answer on a hosted runner whose disk storagekitd alone holds, as
// go-files' daily run 49787054821 found it on macos-26-intel: pid 260, root.
var storagekitd = Holder{Command: "storagekitd", PID: 260, UID: 0}

// On a hosted runner, a disk that nothing mounted from it and storagekitd alone, as root, holds
// past the deadline is no red: the cleanup tries every way it tries for a red, then logs the fixed
// line the nightly's job log counts, and keeps the hold for Excused, which answers it for that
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
	b.holding = []Holder{storagekitd}
	image := img + "-held"
	got := &said{TB: t}
	detach(got, b.host(), image, mnt, Ejects())
	if len(got.errs) != 0 {
		t.Fatalf("the test failed with %q, and want no failure", got.errs)
	}
	// The same hold on a developer's Mac, red: the cleanup's tries are the same, only its end differs.
	red := newBusy(t, time.Hour)
	red.unmount = time.Second
	red.holding = []Holder{storagekitd}
	detach(&said{TB: t}, red.host(), img+"-held-red", mnt, Ejects())
	if len(b.tries) < 11 || !slices.Equal(b.tries, red.tries) {
		t.Errorf("the ways were tried at %v, and want them tried as for a red, at %v", b.tries, red.tries)
	}
	line := "imagetest: held by storagekitd: pid=260 disk=" + disk + " test=" + t.Name()
	if len(got.logs) != 1 || !strings.HasPrefix(got.logs[0], line+"\n") || strings.Count(got.logs[0], "Resource busy") != len(b.tries) {
		t.Errorf("the cleanup logged %q, and want one log that begins %q and names all %d tries", got.logs, line, len(b.tries))
	}
	if b.holdAsks != 1 {
		t.Errorf("root's lsof was asked %d times, and want once", b.holdAsks)
	}
	if !Excused(got, image, disk) || len(got.logs) != 2 || !strings.Contains(got.logs[1], line) {
		t.Errorf("Excused of %s on %s is false or logged %q, and want true, logging its line", image, disk, got.logs)
	}
	if Excused(got, image, "/dev/disk8") {
		t.Errorf("Excused of %s on another disk is true, and want false", image)
	}
	if Excused(got, img+"-never-held", disk) {
		t.Errorf("Excused of an image no cleanup excused is true, and want false")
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
		name    string
		hosted  bool
		mounted bool
		holding []Holder
		holdErr error
		why     string
		asks    int
	}{
		{"a developer's Mac", false, false, []Holder{storagekitd}, nil, "GITHUB_ACTIONS is not true", 0},
		{"a volume still mounted", true, true, []Holder{storagekitd}, nil, "is mounted on or beneath the image's folder", 0},
		{"root's lsof failing", true, false, nil, errors.New("sudo -n lsof: signal: killed"), "root's lsof failed: sudo -n lsof: signal: killed", 1},
		{"root's lsof naming nobody", true, false, nil, nil, "root's lsof names no process", 1},
		{"storagekitd and another", true, false, []Holder{storagekitd, mds}, nil, "root's lsof names 2 processes", 1},
		{"storagekitd not as root", true, false, []Holder{{Command: "storagekitd", PID: 260, UID: 501}}, nil, "storagekitd not as root", 1},
		{"another process as root", true, false, []Holder{mds}, nil, "not storagekitd", 1},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			b := newBusy(t, time.Hour)
			if !c.mounted {
				b.unmount = time.Second
			}
			b.hosted, b.holding, b.holdErr = c.hosted, c.holding, c.holdErr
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
		{"one process, its file sets", "p260\ncstoragekitd\nu0\nf3\nn/dev/rdisk2\n", []Holder{storagekitd}, ""},
		{"two processes", "p260\ncstoragekitd\nu0\nf3\np99\ncmds_stores\nu501\nf7\n", []Holder{storagekitd, {Command: "mds_stores", PID: 99, UID: 501}}, ""},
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
