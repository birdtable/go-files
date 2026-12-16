package childtest

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec" //nolint:depguard // cli.process.1: the tests start this test binary as the children the check is about
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/birdtable/go-testkit"
)

// The arguments that start this test binary as a helper process instead of its tests.
const (
	orphanArg   = "childtest-orphan"    // starts a lingering process and exits without waiting for it
	lingerArg   = "childtest-linger"    // runs until it is killed, or ten minutes have passed
	plantRunArg = "childtest-plant-run" // a run whose one step starts an orphan, under Main
	// a run whose one step starts the executable its next argument names, lingering, and writes
	// the held line its last names, under Main
	plantHelperArg = "childtest-plant-helper"
)

// TestMain runs this binary as a helper process when it is started so, and otherwise runs the tests
// under Main, which fails the run where a process they started outlives them.
func TestMain(m *testing.M) {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case orphanArg:
			os.Exit(orphan())
		case lingerArg:
			<-time.After(10 * time.Minute) // a process the check does not end ends here, not 12 hours on
			os.Exit(0)
		case plantRunArg:
			code, err := Main(planted{})
			fmt.Fprintln(os.Stdout, err) //nolint:forbidigo // the planted run says Main's error on its stdout, the pipe the test reads
			os.Exit(code)
		case plantHelperArg:
			code, err := Main(helperRun{exe: os.Args[2], line: os.Args[3]}, testkit.Keep(HeldFile, "GITHUB_ACTIONS"))
			fmt.Fprintln(os.Stdout, err) //nolint:forbidigo // the planted run says Main's error on its stdout, the pipe the test reads
			os.Exit(code)
		}
	}
	code, err := Main(m)
	if err != nil {
		panic(err)
	}
	os.Exit(code)
}

// planted is a run of one step that starts an orphan and passes: the run Main must fail.
type planted struct{}

func (planted) Run() int {
	if err := self(context.Background(), orphanArg).Run(); err != nil {
		fmt.Fprintln(os.Stdout, "the orphan:", err) //nolint:forbidigo // the planted run says its own failure on its stdout, the pipe the test reads
		return 2
	}
	return 0
}

// orphan starts a lingering process, with no stream of its own, and exits without waiting for it:
// a helper that leaves its child to run on when its parent ends.
func orphan() int {
	if err := self(context.Background(), lingerArg).Start(); err != nil {
		return 2
	}
	return 0
}

// self is this test binary again with args, its streams none, so a process left running holds no
// pipe of the test's.
func self(ctx context.Context, args ...string) *exec.Cmd {
	exe, err := os.Executable()
	if err != nil {
		exe = os.Args[0]
	}
	return exec.CommandContext(ctx, exe, args...) //nolint:gosec // this test binary again, with the test's own arguments
}

// A run whose step starts a helper that starts a process and exits, leaving that process to run
// on, fails, though the step passed: Main's error says a process the tests started outlived them
// and was killed, and the run exits 1. The planted run is a child of this test, Marked, so a
// process the planted run's check left would fail this test too.
//
// What it costs when this fails: a helper that ignores its parent's exit, as the lint-a that ran
// 12 hours did, passes its run and runs on, unseen, until a person kills it.
func TestAProcessThatOutlivesTheRunFailsTheRun(t *testing.T) {
	t.Parallel()
	cmd := self(t.Context(), plantRunArg)
	Mark(t, cmd)
	out, err := cmd.CombinedOutput()
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() != 1 ||
		!strings.Contains(string(out), "the tests started outlived them, and were ended") || !strings.Contains(string(out), ", killed") {
		t.Errorf("the planted run ends %v, and says:\n%s\nwant exit 1, and the lingering process named and killed", err, out)
	}
}

// Mark keeps the environment cmd was given, and puts the test's mark, nested in the run's, in the
// place of a mark it held, so the child carries one mark, the test's.
//
// What it costs when this fails: a child Marked after its Env was set runs without the variables
// the test gave it, or with two marks, one of which a check would read, and a process that
// outlives its test is not found by its test's mark.
func TestMarkKeepsTheEnvironmentAndGivesOneMark(t *testing.T) {
	t.Parallel()
	cmd := self(t.Context(), lingerArg)
	cmd.Env = []string{"A=1", Var + "=planted", "B=2"}
	Mark(t, cmd)
	run.mu.Lock()
	mark, runMark := run.tests[t], run.mark
	run.mu.Unlock()
	if want := []string{"A=1", "B=2", Var + "=" + mark}; !slices.Equal(cmd.Env, want) {
		t.Errorf("Mark gives %q, want %q", cmd.Env, want)
	}
	if mark == runMark || !within(mark, runMark) {
		t.Errorf("the test's mark %q is not one nested in the run's %q", mark, runMark)
	}
}

// helperRun is a run of one step that starts exe, lingering, says its pid on its stdout as
// helper=<pid>, and passes, leaving it to run on. Before it passes it appends to the file
// HeldFile names an excused hold's fixed line as line says: "excused", the line that names the
// process as its disk's helper, written by this run; "unrecorded", a line that names another
// helper; "other-run", the line naming the process, written by another run's test. The listing
// says the process serves the line's disk, /dev/disk9, except where line is "reused", where the
// listing says the pid serves no disk (a later process took it), and "other-disk", where it says
// the process serves another disk.
type helperRun struct{ exe, line string }

func (h helperRun) Run() int {
	cmd := exec.CommandContext(context.Background(), h.exe, lingerArg) //nolint:gosec // this test binary, by the name the test gave its copy
	if err := cmd.Start(); err != nil {
		fmt.Fprintln(os.Stdout, "the helper:", err) //nolint:forbidigo // the planted run says its own failure on its stdout, the pipe the test reads
		return 2
	}
	pid, mark := cmd.Process.Pid, RunMark()
	served := []string{"/dev/disk9", "/dev/disk9s1"}
	fmt.Fprintf(os.Stdout, "helper=%d\n", pid) //nolint:forbidigo // the planted run says the helper's pid on its stdout, the pipe the test reads
	switch h.line {
	case "unrecorded":
		pid++
	case "other-run":
		mark = "1800000000-1"
	case "reused":
		served = nil
	case "other-disk":
		served = []string{"/dev/disk12", "/dev/disk12s1"}
	}
	helper := cmd.Process.Pid
	run.mu.Lock()
	run.listed = func(p int) ([]string, error) {
		if p != helper {
			return nil, nil
		}
		return served, nil
	}
	run.mu.Unlock()
	line := fmt.Sprintf("%spid=260 disk=/dev/disk9 helper=%d run=%s test=TestPlanted\n", HeldPrefix, pid, mark)
	if err := os.WriteFile(os.Getenv(HeldFile), []byte(line), 0o600); err != nil {
		fmt.Fprintln(os.Stdout, "the line:", err) //nolint:forbidigo // the planted run says its own failure on its stdout, the pipe the test reads
		return 2
	}
	return 0
}
