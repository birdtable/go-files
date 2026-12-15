package lock

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec" //nolint:depguard // cli.process.1: the tests start this test binary again as the second process a lock keeps out; the module has no runner
	"testing"
	"time"

	"github.com/birdtable/go-files/internal/childtest"
)

// helperArg starts this test binary as a helper process instead of its tests
// (TestMain): a second process to hold the lock, or to make a lock file under
// a umask.
const helperArg = "lock-helper"

// helper runs the helper process mode names, and is its exit code:
//
//   - hold <path>: takes the lock, notes {"by":"helper"}, says "held" on its
//     stdout, and holds the lock until its stdin ends;
//   - try <path>: takes the lock once and says "won" or "held" (try);
//   - parent <path>: takes the lock with no note, starts a child helper on its own stdin, stdout and
//     stderr, says "held", and lets go once the child has exited (parent);
//   - child: reads its stdin until it ends, then says "child ended" (child);
//   - slotwait <dir>: waits for a slot of two below dir and holds it until its stdin ends;
//   - slothold <dir>: takes a slot of two below dir and holds it so (slotHold);
//   - zoned <path>: holds as hold does, with its local zone 5:45 east of UTC, set in the process
//     and not by TZ, which Go reads on Unix alone and drops for UTC where the zone is missing;
//   - umask <octal> <path>: takes the lock under that umask (Unix).
func helper(mode string, args []string) int {
	err := fmt.Errorf("unknown helper mode %q %q", mode, args)
	switch {
	case mode == "hold" && len(args) == 1:
		err = hold(args[0])
	case mode == "try" && len(args) == 1:
		err = try(args[0])
	case mode == "parent" && len(args) == 1:
		err = parent(args[0])
	case mode == "child" && len(args) == 0:
		err = child()
	case mode == "slotwait" && len(args) == 1:
		err = slotHold(args[0], false)
	case mode == "slothold" && len(args) == 1:
		err = slotHold(args[0], true)
	case mode == "zoned" && len(args) == 1:
		time.Local = time.FixedZone("+0545", 5*3600+45*60) // this process alone, before any goroutine of its own reads the zone
		err = hold(args[0])
	case mode == "umask" && len(args) == 2:
		err = umaskTake(args[0], args[1])
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err) //nolint:forbidigo // the helper process says why it failed on its stderr, which the test reads
		return 1
	}
	return 0
}

func hold(path string) error {
	l, err := Take(path, path+".holder")
	if err != nil {
		return err
	}
	if err := l.Note(map[string]string{"by": "helper"}); err != nil {
		return err
	}
	fmt.Fprintln(os.Stdout, "held") //nolint:forbidigo // the helper process tells the test it holds the lock on its stdout, the pipe the test reads
	if _, err := io.Copy(io.Discard, os.Stdin); err != nil {
		return err
	}
	return l.Release()
}

// parent holds the lock at path over a child's run, as lock/README.md says a program does: it
// starts the child once it holds the lock, hands it no file but its own stdin, stdout and stderr,
// and lets go once the child has exited.
func parent(path string) error {
	l, err := Take(path, "")
	if err != nil {
		return err
	}
	exe, err := os.Executable()
	if err != nil {
		return errors.Join(err, l.Release())
	}
	c := exec.CommandContext(context.Background(), exe, helperArg, "child") //nolint:gosec // this test binary again, as the child helper
	c.Stdin, c.Stdout, c.Stderr = os.Stdin, os.Stdout, os.Stderr            //nolint:forbidigo // the child is handed the helper parent's own stdin, stdout and stderr, the pipes the test reads, and no other file
	if err := c.Start(); err != nil {
		return errors.Join(err, l.Release())
	}
	fmt.Fprintln(os.Stdout, "held") //nolint:forbidigo // the helper process tells the test it holds the lock on its stdout, the pipe the test reads
	return errors.Join(c.Wait(), l.Release())
}

// child runs until its stdin ends, which the test holds open, and then says so: a line read after
// its parent was killed is one a live child wrote.
func child() error {
	if _, err := io.Copy(io.Discard, os.Stdin); err != nil {
		return err
	}
	fmt.Fprintln(os.Stdout, "child ended") //nolint:forbidigo // the helper process tells the test it ran to its end on its stdout, the pipe the test reads
	return nil
}

// helperCmd is this test binary as a helper process in mode, ended with the test, and Marked: one
// that outlives the test's cleanups fails it (childtest.Mark).
func helperCmd(t *testing.T, mode string, args ...string) *exec.Cmd {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), exe, append([]string{helperArg, mode}, args...)...) //nolint:gosec // this test binary again, with the test's own arguments
	childtest.Mark(t, cmd)
	return cmd
}

// holding starts a hold helper on path and returns once it holds the lock,
// with the helper and its stdin, which ends the hold when closed.
func holding(t *testing.T, path string) (*exec.Cmd, io.WriteCloser) {
	t.Helper()
	cmd, in, line := started(t, "hold", path)
	if line != "held\n" {
		t.Fatalf("the helper did not take the lock: %q", line)
	}
	return cmd, in
}

// started starts a helper in mode and returns once it says its first line, with the helper, its
// stdin, which ends a hold when closed, and that line. A helper that says none fails the test
// with its stderr.
func started(t *testing.T, mode string, args ...string) (*exec.Cmd, io.WriteCloser, string) {
	t.Helper()
	cmd, in, out, stderr := startHelper(t, mode, args...)
	line, err := out.ReadString('\n')
	if err != nil {
		_ = in.Close()
		_ = cmd.Wait()
		t.Fatalf("the %s helper said %q, %v, %s", mode, line, err, stderr.String())
	}
	return cmd, in, line
}

// startHelper starts a helper in mode, with its stdin, its stdout and its stderr, read once it
// has exited; a cleanup ends its stdin and waits for it.
func startHelper(t *testing.T, mode string, args ...string) (*exec.Cmd, io.WriteCloser, *bufio.Reader, *bytes.Buffer) {
	t.Helper()
	cmd := helperCmd(t, mode, args...)
	stderr := new(bytes.Buffer)
	cmd.Stderr = stderr
	in, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = in.Close()
		_ = cmd.Wait()
	})
	return cmd, in, bufio.NewReader(out), stderr
}

// exitStderr is what a helper run by Output said on its stderr before it failed, or "".
func exitStderr(err error) string {
	if exit, ok := errors.AsType[*exec.ExitError](err); ok {
		return string(exit.Stderr)
	}
	return ""
}

// plantLink makes a symbolic link at link to target. On Windows the test session makes one
// without elevation, as developer mode is on there, so a refusal fails the test like any other.
func plantLink(t *testing.T, target, link string) {
	t.Helper()
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
}
