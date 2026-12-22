package imagetest

import (
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/go-files/internal/childtest"
)

// keptArg, after the test flags' --, starts a test binary as Kept's child, which reads the
// variables instead of starting one.
const keptArg = "imagetest-kept"

// keptHeld is the file Kept's child is given in HeldFile. It is never opened.
const keptHeld = "/imagetest-kept/held"

// Kept fails t unless HeldFile and GITHUB_ACTIONS, set where the package's test binary starts,
// reach its tests: the TestMain keeps both. testkit.Main clears every variable it is not told to
// keep, so a TestMain that drops either leaves an excused hold with no file to write its line to,
// and childtest with no line to spare the disk's helper by, and every hosted hold red. Kept starts
// the binary again, running t's test alone with both set, and that child fails unless it sees
// both as they were given, and a mark on its run (childtest.RunMark), without which that line names
// no run: a TestMain that is not childtest.Main gives none. t is the package's test that calls Kept
// and nothing else.
func Kept(t *testing.T) {
	t.Helper()
	if slices.Contains(os.Args, keptArg) {
		for name, want := range map[string]string{HeldFile: keptHeld, "GITHUB_ACTIONS": "true"} {
			if got := os.Getenv(name); got != want { //nolint:forbidigo // cli.config.3: the variables the TestMain must keep, read where its tests run
				t.Errorf("%s is %q in the tests, and was %q where the binary started: the TestMain does not keep it (testkit.Keep)", name, got, want)
			}
		}
		if childtest.RunMark() == "" {
			t.Error("the run has no mark while its tests run: the TestMain is not childtest.Main")
		}
		return
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatalf("the test binary: %v", err)
	}
	cmd := exec.CommandContext(t.Context(), exe, "-test.run=^"+regexp.QuoteMeta(t.Name())+"$", "-test.count=1", "-test.v", "--", keptArg) //nolint:forbidigo,gosec // cli.process.1, G204: this test binary again, running t's test, the process the variables must reach
	cmd.Env = append(slices.DeleteFunc(os.Environ(), func(kv string) bool {                                                               //nolint:forbidigo // cli.config.3: the test's environment, given to its child but the two variables
		return strings.HasPrefix(kv, HeldFile+"=") || strings.HasPrefix(kv, "GITHUB_ACTIONS=")
	}), HeldFile+"="+keptHeld, "GITHUB_ACTIONS=true")
	out, err := cmd.CombinedOutput()
	if err != nil || !strings.Contains(string(out), "--- PASS: "+t.Name()) {
		t.Errorf("the test binary run with %s and GITHUB_ACTIONS set ends %v, and says:\n%s\nwant %s passed, both seen by the tests", HeldFile, err, out, t.Name())
	}
}
