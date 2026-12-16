//go:build linux || darwin

package childtest

import (
	"errors"
	"os"
	"os/exec" //nolint:depguard // cli.process.1: the tests start this test binary as the children the check is about
	"path/filepath"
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
	left, _, err := leftover(func(v string) bool { return within(v, mark) })
	if err != nil || len(left) != 1 || !strings.HasSuffix(left[0], ", killed") {
		t.Fatalf("leftover gives %q, %v, want the one lingering process, killed", left, err)
	}
	if again, _, err := leftover(func(v string) bool { return within(v, mark) }); err != nil || len(again) != 0 {
		t.Errorf("a second leftover gives %q, %v, want none", again, err)
	}
}

// Marked names, by its executable's name, a process the run's tests started, which carries the
// run's mark, while it runs, and not once it has ended; and no process for a name none runs.
//
// What it costs when this fails: imagetest's cleanup waits for no diskimages-helper the run
// started that its image's listing does not name, as hdiutil create -fs's own is, and childtest
// ends that helper and fails a run whose every test passed (go-files#205's run 49802205425).
func TestMarkedNamesTheRunsProcessesByTheirExecutablesName(t *testing.T) {
	t.Parallel()
	cmd := self(t.Context(), lingerArg)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	name := filepath.Base(cmd.Path)
	if pids, err := Marked(name); err != nil || !slices.Contains(pids, cmd.Process.Pid) {
		t.Errorf("Marked(%q) = %v, %v, and want the run's lingering process, pid %d, among them", name, pids, err, cmd.Process.Pid)
	}
	if pids, err := Marked(name + "-none"); err != nil || len(pids) != 0 {
		t.Errorf("Marked of a name no process runs = %v, %v, and want none", pids, err)
	}
	if err := cmd.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	_ = cmd.Wait() // killed, as the test killed it; it is gone either way
	if pids, err := Marked(name); err != nil || slices.Contains(pids, cmd.Process.Pid) {
		t.Errorf("Marked(%q) once its process has ended = %v, %v, and want pid %d not among them", name, pids, err, cmd.Process.Pid)
	}
}

// TestALinuxCommandLinesExecutableIsItsFirstArgumentAlone checks fromCmdline: Marked names a Linux
// process by its first argument, whatever slashes the arguments after it carry, as a test binary's
// own -test.run and -test.testlogfile do (go-files#206's run 49810301295, ubuntu-24.04-arm).
func TestALinuxCommandLinesExecutableIsItsFirstArgumentAlone(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, raw, exe, argv string
	}{
		{"a slash after it", "/tmp/go-build1/b001/childtest.test\x00-test.run=^TestX$\x00-test.testlogfile=/tmp/go-build1/b001/testlog.txt\x00", "/tmp/go-build1/b001/childtest.test", "/tmp/go-build1/b001/childtest.test -test.run=^TestX$ -test.testlogfile=/tmp/go-build1/b001/testlog.txt"},
		{"alone", "/usr/bin/sleep\x00", "/usr/bin/sleep", "/usr/bin/sleep"},
		{"gone", "", "", ""},
	} {
		p := fromCmdline(7, []byte(c.raw))
		if p.pid != 7 || p.exe != c.exe || p.argv != c.argv {
			t.Errorf("%s: fromCmdline = %+v, and want pid 7, exe %q, argv %q", c.name, p, c.exe, c.argv)
		}
		if got := filepath.Base(p.exe); c.exe != "" && got != filepath.Base(c.exe) {
			t.Errorf("%s: the name Marked reads is %q, and want %q", c.name, got, filepath.Base(c.exe))
		}
	}
}
