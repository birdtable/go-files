package childtest

import (
	"errors"
	"slices"
	"strings"
	"testing"
)

// A survivor is spared only on a hosted runner, only where it runs diskimages-helper, only where a
// line of the held file is an excused hold's, written by a test of this run, that names it as its
// disk's helper, and only where the listing says it serves that disk now. A helper of a disk no
// line names, a process that is not a helper though a line names its pid, a line another run
// wrote, a line with no disk's device node or no helper, a pid the listing says serves no disk or
// another disk than its line's (a helper whose image came off, or a pid a later helper took), a
// listing that cannot be read, and every survivor on a developer's Mac, are ended.
//
// What it costs when this fails: a hosted run that storagekitd held a disk of fails on the
// image's own helper, which the excused hold keeps running, and the hold the 14:10Z ruling excused
// is red anyway; or a survivor the run left, a helper of a disk no hold was excused for, or a
// process that took an excused helper's pid, is spared, and runs on unseen.
func TestASurvivorIsSparedOnlyAsTheHelperOfADiskThisRunExcused(t *testing.T) {
	t.Parallel()
	const mark = "1800000000-41"
	match := func(v string) bool { return within(v, mark) }
	helper := proc{pid: 4182, argv: "diskimages-helper", exe: "/System/Library/PrivateFrameworks/DiskImages2.framework/Versions/A/Resources/diskimages-helper"}
	other := proc{pid: 4183, argv: "sleep 600", exe: "/bin/sleep"}
	line := func(fields string) string { return HeldPrefix + "pid=260 " + fields + " test=TestX" }
	excused := line("disk=/dev/disk9 helper=4182 run=" + mark + ":7")
	disks := func(by map[int][]string, err error) func(int) ([]string, error) {
		return func(pid int) ([]string, error) { return by[pid], err }
	}
	serving := disks(map[int][]string{4182: {"/dev/disk9", "/dev/disk9s1"}, 4183: {"/dev/disk9"}}, nil)
	check := func(name string, hosted bool, lines []string, serves func(int) ([]string, error), spare bool) {
		t.Helper()
		end, said := spared([]proc{helper, other}, hosted, lines, match, serves)
		want := []proc{helper, other}
		if spare {
			want = []proc{other}
		}
		if !slices.Equal(end, want) || len(said) != 2-len(want) {
			t.Errorf("%s: ended %v, saying %q; want %v ended", name, end, said, want)
			return
		}
		if spare && (!strings.Contains(said[0], "pid 4182") || !strings.HasSuffix(said[0], "spared: "+excusedOf(lines))) {
			t.Errorf("%s: says %q, and want the helper named, spared, with its line", name, said)
		}
	}
	for _, c := range []struct {
		name   string
		hosted bool
		lines  []string
		spared bool
	}{
		{"the helper of a disk this run excused", true, []string{"", excused, ""}, true},
		{"its line written by the run, not one of its tests", true, []string{line("disk=/dev/disk9 helper=4182 run=" + mark)}, true},
		{"a developer's Mac", false, []string{excused}, false},
		{"no line", true, nil, false},
		{"a disk no line names", true, []string{line("disk=/dev/disk9 helper=4999 run=" + mark)}, false},
		{"another run's line", true, []string{line("disk=/dev/disk9 helper=4182 run=1800000000-1")}, false},
		{"a run whose mark the run's begins", true, []string{line("disk=/dev/disk9 helper=4182 run=" + mark + "0")}, false},
		{"no run", true, []string{line("disk=/dev/disk9 helper=4182")}, false},
		{"no disk", true, []string{line("helper=4182 run=" + mark)}, false},
		{"no helper read", true, []string{line("disk=/dev/disk9 helper=0 run=" + mark)}, false},
		{"a helper that is no number", true, []string{line("disk=/dev/disk9 helper=41x2 run=" + mark)}, false},
		{"another holder's line", true, []string{strings.Replace(excused, "storagekitd", "mds", 1)}, false},
		{"the line's first helper another", true, []string{line("disk=/dev/disk9 helper=4999 helper=4182 run=" + mark)}, false},
	} {
		check(c.name, c.hosted, c.lines, serving, c.spared)
	}
	// The listing, asked at the run's end, says which disks the pid serves now: the line's pid is
	// spared only where it still serves the line's disk.
	for _, c := range []struct {
		name   string
		serves func(int) ([]string, error)
		spared bool
	}{
		{"a pid reused by a helper that serves no disk", disks(map[int][]string{4182: nil}, nil), false},
		{"a helper on another disk", disks(map[int][]string{4182: {"/dev/disk12", "/dev/disk12s1"}}, nil), false},
		{"a helper on a slice of the line's disk only", disks(map[int][]string{4182: {"/dev/disk9s1"}}, nil), false},
		{"a listing that cannot be read", disks(map[int][]string{4182: {"/dev/disk9"}}, errors.New("hdiutil info: exit status 1")), false},
		{"a helper of two disks, one of them its line's", disks(map[int][]string{4182: {"/dev/disk12", "/dev/disk9"}}, nil), true},
	} {
		check(c.name, true, []string{excused}, c.serves, c.spared)
	}
	// Two holds that name one pid, as two lines: the disk it serves now is the line it is spared by.
	two := []string{line("disk=/dev/disk12 helper=4182 run=" + mark), excused}
	if end, said := spared([]proc{helper}, true, two, match, serving); len(end) != 0 || len(said) != 1 || !strings.HasSuffix(said[0], "spared: "+excused) {
		t.Errorf("two lines that name one helper, one of its disk: ended %v, saying %q; want it spared by %q", end, said, excused)
	}
	// A line names a process as a helper by its pid, but only a diskimages-helper is spared.
	if end, _ := spared([]proc{other}, true, []string{line("disk=/dev/disk9 helper=4183 run=" + mark)}, match, serving); !slices.Equal(end, []proc{other}) {
		t.Errorf("a process a line names that is not a helper: ended %v, and want it ended", end)
	}
}

// excusedOf is the one line of lines that is not empty.
func excusedOf(lines []string) string { return strings.Join(lines, "") }
