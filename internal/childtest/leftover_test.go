//go:build linux || darwin

package childtest

import (
	"errors"
	"os"
	"os/exec" //nolint:depguard // cli.process.1: the tests start this test binary as the children the check is about
	"slices"
	"strings"
	"testing"
)

// plantTestArg, after --, runs TestPlantedLeak's plant.
const plantTestArg = "childtest-plant-test"

// A test that starts a helper, Marked, which starts a process and exits, leaving that process to
// run on, fails by its own name once its cleanups have run: its check, the cleanup Mark gave it,
// says the process outlived it and was killed, and the run's check finds none left. On Linux and
// macOS, where a process's mark is read; Windows's check is the run's, which
// TestAProcessThatOutlivesTheRunFailsTheRun holds.
//
// What it costs when this fails: the test that left a process running passes, and the process is
// found, if at all, at the run's end, by no test's name.
func TestAProcessThatOutlivesItsTestFailsTheTest(t *testing.T) {
	t.Parallel()
	cmd := self(t.Context(), "-test.run=^TestPlantedLeak$", "-test.count=1", "-test.v", "--", plantTestArg)
	Mark(t, cmd)
	out, err := cmd.CombinedOutput()
	var exit *exec.ExitError
	s := string(out)
	if !errors.As(err, &exit) || exit.ExitCode() != 1 || !strings.Contains(s, "--- FAIL: TestPlantedLeak") ||
		!strings.Contains(s, "a process the test started outlived it: pid ") || !strings.Contains(s, ", killed") ||
		strings.Contains(s, "outlived them") {
		t.Errorf("the planted test's run ends %v, and says:\n%s\nwant TestPlantedLeak failed by its own check, the process killed, and none left for the run's", err, s)
	}
}

// TestPlantedLeak is TestAProcessThatOutlivesItsTestFailsTheTest's plant: it does nothing unless
// its run was given plantTestArg, and there it starts an orphan, Marked, and passes.
func TestPlantedLeak(t *testing.T) {
	t.Parallel()
	if !slices.Contains(os.Args, plantTestArg) {
		return // a plant, run only by the test above
	}
	cmd := self(t.Context(), orphanArg)
	Mark(t, cmd)
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
}

// leftover finds a process by its mark, kills it, and says so, and a second leftover finds none.
//
// What it costs when this fails: the check finds no process a test left, or one it killed is
// still there and is said killed.
func TestLeftoverKillsAProcessByItsMark(t *testing.T) {
	t.Parallel()
	own, err := newMark()
	if err != nil {
		t.Fatal(err)
	}
	cmd := self(t.Context(), orphanArg)
	Mark(t, cmd)
	mark := cmd.Env[len(cmd.Env)-1][len(Var)+1:] + ":" + own
	cmd.Env[len(cmd.Env)-1] = Var + "=" + mark
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
	left, err := leftover(func(v string) bool { return within(v, mark) })
	if err != nil || len(left) != 1 || !strings.HasSuffix(left[0], ", killed") {
		t.Fatalf("leftover gives %q, %v, want the one lingering process, killed", left, err)
	}
	if again, err := leftover(func(v string) bool { return within(v, mark) }); err != nil || len(again) != 0 {
		t.Errorf("a second leftover gives %q, %v, want none", again, err)
	}
}
