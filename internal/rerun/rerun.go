// Package rerun is what trusttest's BindRun and FUSERun share: a test binary that runs itself again,
// exactly the calling test, and takes that run's result for the test's. It starts no process: its
// caller builds the command, and gives the run again the marker Start.Mark makes. It is the tests'
// helpers' alone.
package rerun

import (
	"flag" //nolint:depguard // cli.config.7: this package parses no flag; it reads the test binary's -test.v and -test.timeout, which the testing package parsed, to give them to the run again
	"os"
	"regexp"
	"strings"
	"testing"
)

// Start is what a process started with: whether it is a run again, whether it runs under CI, as its
// environment said or, in a run again, its marker, and, in a run again, the test it was run for and
// where that test's result goes: BindRun's file, or the word FUSERun knows it by in the output.
type Start struct {
	Child bool
	CI    bool
	Name  string
	Out   string
}

// StartOf is the start of a process whose marker is mark, "" where it has none, and which is under CI
// where ci. Any marker makes it a run again, so a malformed one never leads to another.
func StartOf(mark string, ci bool) Start {
	if mark == "" {
		return Start{CI: ci}
	}
	under, rest, _ := strings.Cut(mark, ":")
	name, out, _ := strings.Cut(rest, "\n")
	return Start{Child: true, CI: under == "1", Name: name, Out: out}
}

// Mark is the marker of a run again of the test name, whose result goes to the file out: "1:" where
// this process is under CI, "0:" where not, then the name, a newline, which no test's name holds, and
// out, where the result goes.
func (s Start) Mark(name, out string) string {
	ci := "0"
	if s.CI {
		ci = "1"
	}
	return ci + ":" + name + "\n" + out
}

// Pattern is the -test.run that names the test name alone, anchored and quoted at each level.
func Pattern(name string) string {
	levels := strings.Split(name, "/")
	for i, l := range levels {
		levels[i] = "^" + regexp.QuoteMeta(l) + "$"
	}
	return "-test.run=" + strings.Join(levels, "/")
}

// Args is the arguments of a run again of the test name: its Pattern, -test.count=1, and this run's
// flags, as lookup gives them; no profile, coverage or output file of this run's, which the run again
// would write over.
func Args(name string, lookup func(string) *flag.Flag, flags ...string) []string {
	args := []string{Pattern(name), "-test.count=1"}
	for _, f := range flags {
		if fl := lookup(f); fl != nil {
			args = append(args, "-"+f+"="+fl.Value.String())
		}
	}
	return args
}

// Report makes a run again's result t's, run being how a message names that run: res is what it
// recorded, rerr the read's error, werr its wait's, and out what it printed. A skip under CI fails t.
func (s Start) Report(t testing.TB, run, res string, rerr, werr error, out string) {
	t.Helper()
	switch {
	case werr != nil || res == "fail":
		t.Fatalf("%s failed (%v):\n%s", run, werr, out)
	case rerr != nil:
		t.Fatalf("%s recorded no result, as where -test.run matched no test: %v\n%s", run, rerr, out)
	case res == "skip" && s.CI:
		t.Fatalf("%s skipped, and under CI a skip fails:\n%s", run, out)
	case res == "skip":
		t.Skipf("%s skipped:\n%s", run, out)
	case res != "pass":
		t.Fatalf("%s recorded %q, and want pass, fail or skip:\n%s", run, res, out)
	}
	if testing.Verbose() {
		t.Logf("%s passed:\n%s", run, out)
	}
}

// Result is t's result, at its end in a run again: pass, fail or skip, a skip under CI failing t first.
// who is the helper a message names.
func (s Start) Result(t testing.TB, who string) string {
	t.Helper()
	switch {
	case t.Failed():
		return "fail"
	case t.Skipped() && s.CI:
		t.Errorf("%s: the test skipped in the namespace made for it, and under CI, as its parent started, a skip fails", who)
		return "fail"
	case t.Skipped():
		return "skip"
	}
	return "pass"
}

// Record writes t's Result to the file Out, for the process that started this run again.
func (s Start) Record(t testing.TB, who string) {
	t.Helper()
	res := s.Result(t, who)
	if s.Out == "" {
		t.Errorf("%s: the run again's marker names no file for the result", who)
		return
	}
	if err := os.WriteFile(s.Out, []byte(res), 0o600); err != nil {
		t.Errorf("%s: write the result for the parent: %v", who, err)
	}
}
