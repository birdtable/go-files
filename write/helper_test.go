package write

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec" //nolint:depguard // cli.process.1: the tests start this test binary again as a writer to kill or a second appender; the module has no runner
	"path/filepath"
	"strconv"
	"testing"

	"github.com/birdtable/go-files/internal/childtest"
)

// helperArg starts this test binary as a helper process instead of its tests (TestMain).
const helperArg = "write-helper"

// helper runs the helper process mode names, and is its exit code:
//
//   - stop <path>: writes "new" over path, and once the temp file is written and closed, before
//     the rename, says "written" on its stdout and waits for its stdin to end, to be killed;
//   - append <path> <tag> <n> <limit>: appends n lines "<tag> <i>" to path, under the cap limit;
//   - append-keep <path> <tag> <n> <limit> <keep>: append's, with KeepAside(keep);
//   - shift-stop <path> <keep>: appends a line to the full log at path with KeepAside(keep), and
//     once the first older log is moved on, says "shifted" on its stdout and waits for its stdin
//     to end, to be killed;
//   - append-after <path> <n>: appends n lines to the Unbounded log at path by AppendAfter, each
//     the number of its last line and one, or 1 where there is none;
//   - run: says "running" on its stdout and waits for its stdin to end, a program Swap replaces
//     while it runs;
//   - umask <octal> <path> <perm>: writes path with Mode(perm), or no Mode when perm is "-",
//     under that umask (Unix).
//   - umask-log <octal> <path> <perm>: appends a line to the log at path, then one past its cap,
//     with LogMode(perm), or none when perm is "-", under that umask (Unix).
func helper(mode string, args []string) int {
	err := fmt.Errorf("unknown helper mode %q %q", mode, args)
	switch {
	case mode == "stop" && len(args) == 1:
		err = File(args[0], []byte("new"), stepWith(func(at string) {
			if at == "written" {
				fmt.Fprintln(os.Stdout, "written")   //nolint:forbidigo // the helper tells the test where it is on its stdout, the pipe the test reads
				_, _ = io.Copy(io.Discard, os.Stdin) // the test kills it here
			}
		}))
	case mode == "run" && len(args) == 0:
		fmt.Fprintln(os.Stdout, "running")   //nolint:forbidigo // the helper tells the test it runs on its stdout, the pipe the test reads
		_, _ = io.Copy(io.Discard, os.Stdin) // the test ends it by closing its stdin
		err = nil
	case mode == "append" && len(args) == 4:
		err = appendLines(args[0], args[1], args[2], args[3])
	case mode == "append-keep" && len(args) == 5:
		var keep int
		if keep, err = strconv.Atoi(args[4]); err == nil {
			err = appendLines(args[0], args[1], args[2], args[3], KeepAside(keep))
		}
	case mode == "shift-stop" && len(args) == 2:
		err = shiftStop(args[0], args[1])
	case mode == "append-after" && len(args) == 2:
		err = countOn(args[0], args[1])
	case mode == "umask-log" && len(args) == 3:
		err = umaskLog(args[0], args[1], args[2])
	case mode == "umask" && len(args) == 3:
		err = umaskWrite(args[0], args[1], args[2])
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err) //nolint:forbidigo // the helper process says why it failed on its stderr, which the test reads
		return 1
	}
	return 0
}

// shiftStop appends a line to the full log at path with KeepAside(keep), and stops at its first
// "shifted", to be killed there.
func shiftStop(path, keep string) error {
	n, err := strconv.Atoi(keep)
	if err != nil {
		return err
	}
	root, err := os.OpenRoot(filepath.Dir(path))
	if err != nil {
		return err
	}
	err = Append(context.Background(), root, filepath.Base(path), []byte("N"), 2, Aside(filepath.Base(path)+".1"), KeepAside(n),
		LogOption(stepWith(func(at string) {
			if at == "shifted" {
				fmt.Fprintln(os.Stdout, "shifted")   //nolint:forbidigo // the helper tells the test where it is on its stdout, the pipe the test reads
				_, _ = io.Copy(io.Discard, os.Stdin) // the test kills it here
			}
		})))
	return errors.Join(err, root.Close())
}

func appendLines(path, tag, count, most string, opts ...LogOption) error {
	n, err := strconv.Atoi(count)
	if err != nil {
		return err
	}
	limit, err := strconv.ParseInt(most, 10, 64)
	if err != nil {
		return err
	}
	root, err := os.OpenRoot(filepath.Dir(path))
	if err != nil {
		return err
	}
	for i := range n {
		if err := Append(context.Background(), root, filepath.Base(path), []byte(tag+" "+strconv.Itoa(i)), limit, append([]LogOption{Aside(filepath.Base(path) + ".1")}, opts...)...); err != nil {
			return errors.Join(err, root.Close())
		}
	}
	return root.Close()
}

// countOn appends count lines to the Unbounded log at path, each its last line's number and one.
func countOn(path, count string) error {
	n, err := strconv.Atoi(count)
	if err != nil {
		return err
	}
	root, err := os.OpenRoot(filepath.Dir(path))
	if err != nil {
		return err
	}
	for range n {
		if err := AppendAfter(context.Background(), root, filepath.Base(path), counted, 0, Unbounded()); err != nil {
			return errors.Join(err, root.Close())
		}
	}
	return root.Close()
}

// counted is the line after last in a count: its number and one, or 1 where there is no line.
func counted(last []byte) ([]byte, error) {
	if last == nil {
		return []byte("1"), nil
	}
	i, err := strconv.Atoi(string(last))
	if err != nil {
		return nil, fmt.Errorf("the last line %q is no count: %w", last, err)
	}
	return []byte(strconv.Itoa(i + 1)), nil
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

// plantLink makes a symbolic link at link to target, which a relative target names from link's
// folder, as an os.Root of that folder follows it. On Windows the test session makes one without
// elevation, as developer mode is on there, so a refusal fails the test like any other.
func plantLink(t *testing.T, target, link string) {
	t.Helper()
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
}

// panics is whether f panics.
func panics(f func()) (did bool) {
	defer func() { did = recover() != nil }()
	f()
	return false
}
