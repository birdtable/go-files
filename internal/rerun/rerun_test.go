package rerun

import (
	"flag" //nolint:depguard // cli.config.7: the test parses no flag of a program's; Args takes a lookup of them
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// What it costs when this fails: a run again takes itself for the first run and starts another without
// end, or reports to no file, or a skip under CI for a pass.
func TestAMarkerSaysWhatItsStartWas(t *testing.T) {
	t.Parallel()
	for _, ci := range []bool{false, true} {
		got := StartOf(Start{CI: ci}.Mark("TestA/b:c d", "/t/out"), !ci)
		if want := (Start{Child: true, CI: ci, Name: "TestA/b:c d", Out: "/t/out"}); got != want {
			t.Errorf("the start of a run again is %+v, and want %+v", got, want)
		}
		if got := StartOf("", ci); got != (Start{CI: ci}) {
			t.Errorf("with no marker the start is %+v, and want no run again, under CI %v", got, ci)
		}
	}
	if !StartOf("x", false).Child {
		t.Error("a malformed marker is not a run again's, so it would start another")
	}
}

// What it costs when this fails: a run again runs another test than its caller, or a flag this run was
// given has it write over this run's own profile.
func TestTheArgumentsNameOneTestAndTheFlagsAskedFor(t *testing.T) {
	t.Parallel()
	name := "TestA/b.c$|TestB"
	set := flag.NewFlagSet("t", flag.ContinueOnError)
	set.String("test.v", "true", "")
	set.String("test.coverprofile", "/t/cover", "")
	got := Args(name, set.Lookup, "test.v", "test.none")
	if want := []string{Pattern(name), "-test.count=1", "-test.v=true"}; !slices.Equal(got, want) {
		t.Errorf("the arguments are %q, and want %q", got, want)
	}
	levels := strings.Split(strings.TrimPrefix(Pattern(name), "-test.run="), "/")
	if len(levels) != 2 {
		t.Fatalf("the pattern %q has %d levels, and want 2", Pattern(name), len(levels))
	}
	second := regexp.MustCompile(levels[1])
	if !second.MatchString("b.c$|TestB") || second.MatchString("bxc$|TestB") || second.MatchString("TestB") {
		t.Errorf("the pattern's second level, %q, does not match the test's name alone", levels[1])
	}
}

// What it costs when this fails: the process that started a run again reads no result, or another.
func TestARunAgainRecordsItsResult(t *testing.T) {
	t.Parallel()
	out := filepath.Join(t.TempDir(), "result")
	s := Start{Child: true, Out: out}
	s.Record(t, "the test")
	if b, err := os.ReadFile(out); err != nil || string(b) != "pass" {
		t.Errorf("the result is %q (%v), and want pass", b, err)
	}
}
