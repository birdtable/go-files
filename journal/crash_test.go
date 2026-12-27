package journal

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec" //nolint:depguard // cli.process.1: the tests start this test binary again as a change to kill and as a second process at the lock; the module has no runner
	"strconv"
	"strings"
	"testing"

	"github.com/birdtable/go-files/internal/childtest"
	"github.com/birdtable/go-files/lock"
	"github.com/birdtable/go-files/trust"
)

// childArg starts this test binary as a child process instead of its tests (TestMain).
const childArg = "journal-child"

// child runs the child process mode names, and is its exit code:
//
//   - crash <journal> <root> <done|rollback> <n>: runs the four-file change (four) on root as run
//     r1, then Done or RollBack. At the nth boundary it passes, counting only those of the roll
//     back in rollback, it says the boundary's name on its stdout and waits for its stdin to end,
//     to be killed; past the last it says "end" and how many it passed.
//   - forget <journal> <root> <n>: forgets run r1. At the nth boundary it passes it says so and
//     waits, as crash does, and past the last it says "end" and how many it passed.
//   - locked <journal> <root>: tries Begin, Recover, Undo and Forget while the test holds the
//     lock, and exits 0 only when lock refused each, naming the holder.
//   - fsize <journal> <root>: on Unix, appends past its own file-size limit and rolls back
//     (appendPastLimit).
func child(mode string, args []string) int {
	err := fmt.Errorf("unknown child mode %q %q", mode, args)
	switch {
	case mode == "crash" && len(args) == 4:
		err = crash(args[0], args[1], args[2], args[3])
	case mode == "forget" && len(args) == 3:
		err = forget(args[0], args[1], args[2])
	case mode == "locked" && len(args) == 2:
		err = locked(args[0], args[1])
	case mode == "fsize" && len(args) == 2:
		err = appendPastLimit(args[0], args[1])
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err) //nolint:forbidigo // the child says why it failed on its stderr, which the test reads
		return 1
	}
	return 0
}

func crash(dirPath, rootPath, how, nth string) error {
	j, root, err := openBoth(dirPath, rootPath)
	if err != nil {
		return err
	}
	counting, k := how == "done", 0
	if err := stopAt(j, nth, &counting, &k); err != nil {
		return err
	}
	c, err := j.Begin("r1", root, []byte(`{"for":"a crash"}`))
	if err != nil {
		return err
	}
	if err := four(c); err != nil {
		return err
	}
	if how == "done" {
		err = c.Done()
	} else {
		counting = true
		err = c.RollBack()
	}
	if err != nil {
		return err
	}
	fmt.Fprintln(os.Stdout, "end", k) //nolint:forbidigo // the child tells the test how many boundaries it passed
	return nil
}

// stopAt has j count in k the boundaries it passes while counting, and say the nth one's name on
// stdout and wait there for its stdin to end, to be killed.
func stopAt(j *Journal, nth string, counting *bool, k *int) error {
	n, err := strconv.Atoi(nth)
	if err != nil {
		return fmt.Errorf("the boundary to stop at: %w", err)
	}
	j.boundary = func(name string) {
		if !*counting {
			return
		}
		if *k++; *k == n {
			fmt.Fprintln(os.Stdout, name)        //nolint:forbidigo // the child tells the test where it is on its stdout, the pipe the test reads
			_, _ = io.Copy(io.Discard, os.Stdin) // the test kills it here
		}
	}
	return nil
}

func locked(dirPath, rootPath string) error {
	j, root, err := openBoth(dirPath, rootPath)
	if err != nil {
		return err
	}
	_, begin := j.Begin("r2", root, nil)
	for what, err := range map[string]error{"Begin": begin, "Recover": j.Recover(root), "Undo": j.Undo("r0", root), "Forget": j.Forget("r0")} {
		var held lock.Held
		if !errors.As(err, &held) || held.By != os.Getppid() {
			return fmt.Errorf("%s with the lock held answered %w, and want lock's refusal naming process %d", what, err, os.Getppid())
		}
	}
	return nil
}

func openBoth(dirPath, rootPath string) (*Journal, *os.Root, error) {
	dir, err := os.OpenRoot(dirPath)
	if err != nil {
		return nil, nil, err
	}
	root, err := os.OpenRoot(rootPath)
	if err != nil {
		return nil, nil, err
	}
	j, err := Open(dir, trust.Who{})
	return j, root, err
}

// childCmd is this test binary as a child process in mode, ended with the test, and Marked: one
// that outlives the test's cleanups fails it (childtest.Mark).
func childCmd(t *testing.T, mode string, args ...string) *exec.Cmd {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), exe, append([]string{childArg, mode}, args...)...) //nolint:gosec // this test binary again, with the test's own arguments
	childtest.Mark(t, cmd)
	return cmd
}

// killed runs cmd, a child that stops at one boundary, kills it there and answers the boundary's
// name.
func killed(t *testing.T, cmd *exec.Cmd) string {
	t.Helper()
	var stderr strings.Builder
	cmd.Stderr = &stderr
	stdin, err := cmd.StdinPipe()
	must(t, err)
	stdout, err := cmd.StdoutPipe()
	must(t, err)
	must(t, cmd.Start())
	at, err := bufio.NewReader(stdout).ReadString('\n')
	if err != nil || strings.HasPrefix(at, "end") {
		_ = cmd.Wait()
		t.Fatalf("the child never reached its boundary: %q, %v: %s", at, err, stderr.String())
	}
	must(t, cmd.Process.Kill())
	_ = cmd.Wait()
	_ = stdin.Close()
	return strings.TrimSuffix(at, "\n")
}

// What it costs when this fails: a crash at some point of a change, or of its roll back, leaves
// the files neither all as they were nor all as the change made them, or leaves a run Recover
// cannot finish, and a program that journals its changes is left with a half-made one.
func TestACrashAtEveryBoundaryRecoversAllOldOrAllNew(t *testing.T) {
	t.Parallel()
	for _, how := range []string{"done", "rollback"} {
		f := newFixture(t)
		f.plant(oldFiles())
		out, err := childCmd(t, "crash", f.dirPath, f.rootPath, how, "0").Output()
		boundaries, ok := strings.CutPrefix(strings.TrimSpace(string(out)), "end ")
		last, nerr := strconv.Atoi(boundaries)
		if err != nil || !ok || nerr != nil || last < 1 {
			t.Fatalf("%s, never killed, the child answered %q, %v", how, out, err)
		}
		if how == "done" {
			f.want(newFiles())
		} else {
			f.want(oldFiles())
		}
		for n := 1; n <= last; n++ {
			t.Run(fmt.Sprintf("%s/%02d", how, n), func(t *testing.T) {
				t.Parallel()
				f := newFixture(t)
				f.plant(oldFiles())
				at := killed(t, childCmd(t, "crash", f.dirPath, f.rootPath, how, strconv.Itoa(n)))
				must(t, f.j.Recover(f.root))
				runs, err := f.j.Runs()
				must(t, err)
				want, outcome := oldFiles(), "rolled back"
				if len(runs) == 1 && runs[0].Outcome == outcomeDone {
					want, outcome = newFiles(), outcomeDone
				}
				switch {
				case len(runs) > 1, len(runs) == 1 && runs[0].Outcome != outcome:
					t.Errorf("killed at %s, Recover left the runs %+v", at, runs)
				case how == "rollback" && outcome == outcomeDone:
					t.Errorf("killed at %s in a roll back, the run is done", at)
				case how == "done" && at == "after end" && outcome != outcomeDone:
					t.Errorf("killed after the end done was written, the run is %q", outcome)
				}
				f.want(want)
				t.Logf("killed at %s: %s", at, outcome)
			})
		}
	}
}

// What it costs when this fails: a second process changes the files of a run another holds, or
// rolls it back under it.
func TestASecondProcessIsRefusedWhileTheLockIsHeld(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.plant(oldFiles())
	c, err := f.j.Begin("r1", f.root, nil)
	must(t, err)
	must(t, c.Replace("a", []byte("a new")))
	out, err := childCmd(t, "locked", f.dirPath, f.rootPath).CombinedOutput()
	if err != nil {
		t.Errorf("the second process: %v: %s", err, out)
	}
	must(t, c.Done())
}
