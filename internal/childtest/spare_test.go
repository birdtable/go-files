package childtest

import (
	"slices"
	"strings"
	"testing"
)

// A survivor is spared only on a hosted runner, only where it runs diskimages-helper, and only
// where a line of the held file is an excused hold's, written by a test of this run, that names it
// as its disk's helper. A helper of a disk no line names, a process that is not a helper though a
// line names its pid, a line another run wrote, a line with no disk's device node or no helper, and
// every survivor on a developer's Mac, are ended.
//
// What it costs when this fails: a hosted run that storagekitd held a disk of fails on the
// image's own helper, which the excused hold keeps running, and the hold the 14:10Z ruling excused
// is red anyway; or a survivor the run left, or a helper of a disk no hold was excused for, is
// spared, and runs on unseen.
func TestASurvivorIsSparedOnlyAsTheHelperOfADiskThisRunExcused(t *testing.T) {
	t.Parallel()
	const mark = "1800000000-41"
	match := func(v string) bool { return within(v, mark) }
	helper := proc{pid: 4182, argv: "diskimages-helper", exe: "/System/Library/PrivateFrameworks/DiskImages2.framework/Versions/A/Resources/diskimages-helper"}
	other := proc{pid: 4183, argv: "sleep 600", exe: "/bin/sleep"}
	line := func(fields string) string { return HeldPrefix + "pid=260 " + fields + " test=TestX" }
	excused := line("disk=/dev/disk9 helper=4182 run=" + mark + ":7")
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
		end, said := spared([]proc{helper, other}, c.hosted, c.lines, match)
		want := []proc{helper, other}
		if c.spared {
			want = []proc{other}
		}
		if !slices.Equal(end, want) || len(said) != 2-len(want) {
			t.Errorf("%s: ended %v, saying %q; want %v ended", c.name, end, said, want)
			continue
		}
		if c.spared && (!strings.Contains(said[0], "pid 4182") || !strings.HasSuffix(said[0], "spared: "+strings.Join(c.lines, ""))) {
			t.Errorf("%s: says %q, and want the helper named, spared, with its line", c.name, said)
		}
	}
	// A line names a process as a helper by its pid, but only a diskimages-helper is spared.
	if end, _ := spared([]proc{other}, true, []string{line("disk=/dev/disk9 helper=4183 run=" + mark)}, match); !slices.Equal(end, []proc{other}) {
		t.Errorf("a process a line names that is not a helper: ended %v, and want it ended", end)
	}
}
