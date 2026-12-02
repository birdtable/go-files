package main

import (
	"runtime"
	"strings"
	"testing"
)

// TestTheTestStepSaysWhereItRunsWithoutRace holds the test step's line before it starts hatch:
// where hatch's arguments have -race it says nothing; where they have none, as go-task's RACE is
// empty where go list -race says Go has no race detector for the system, it says the run is
// without -race, for which system, and why. go env answers for the system, so the line names the
// one go builds for, GOOS/GOARCH.
//
// What it costs when this fails: a run on windows-11-arm, with no race detector, passes saying
// nothing of it, and a reader takes its green for a race run's; or a run with -race says it has
// none.
func TestTheTestStepSaysWhereItRunsWithoutRace(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		argv []string
		want string
	}{
		{[]string{"hatch", "tests", "-race", "./..."}, ""},
		{[]string{"hatch", "tests", "./..."}, "test: without -race: Go has no race detector for " + runtime.GOOS + "/" + runtime.GOARCH + ", as go list -race says\n"},
	} {
		var stdout, stderr strings.Builder
		g := gate{ctx: t.Context(), getenv: func(string) string { return "" }, stdout: &stream{w: &stdout}, stderr: &stream{w: &stderr}}
		g.without("test", c.argv)
		if stdout.String() != c.want || stderr.Len() != 0 {
			t.Errorf("without(%q) said %q on stdout and %q on stderr, and want %q and nothing", c.argv, stdout.String(), stderr.String(), c.want)
		}
	}
}

// TestLastLineIsTailsLine holds lastLine to what tail -n 1 printed, its newline left out: the
// last line, ended by a newline or not, and nothing for nothing.
//
// What it costs when this fails: a red run's verdict line, hatch's last, is printed cut, or as the
// empty line after it.
func TestLastLineIsTailsLine(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]string{
		"":                    "",
		"one\n":               "one",
		"one\ntwo\n":          "two",
		"one\nhatch tests: x": "hatch tests: x",
	} {
		if got := lastLine([]byte(in)); got != want {
			t.Errorf("lastLine(%q) = %q, want %q", in, got, want)
		}
	}
}
