package scratch

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/birdtable/go-files/internal/childtest"
)

// childArg is the first argument of a run of this test binary as a second process:
//   - make <root> <step>: makes a folder of prefix run-, and at the step, one of makeIn's or
//     "filled" once a file is in it, says the folder's name and waits for its stdin to end.
//   - sweep <root>: sweeps run- and says each Found in a line.
const childArg = "scratch-child"

func child(mode string, args []string) int {
	err := fmt.Errorf("no mode %q with %d arguments", mode, len(args))
	switch {
	case mode == "make" && len(args) == 2:
		err = childMakes(args[0], args[1])
	case mode == "sweep" && len(args) == 1:
		err = childSweeps(args[0])
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err) //nolint:forbidigo // the child says why it failed on its stderr, which the test reads
		return 1
	}
	return 0
}

func childMakes(dir, stop string) error {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return fmt.Errorf("open the root: %w", err)
	}
	reached := func(step, name string) {
		if step == stop {
			fmt.Fprintln(os.Stdout, name)        //nolint:forbidigo // the child tells the test its folder on its stdout, the pipe the test reads
			_, _ = io.Copy(io.Discard, os.Stdin) // the test kills it here
		}
	}
	f, err := makeIn(root, "run-", reached)
	if err != nil {
		return err
	}
	if err := root.WriteFile(f.Name()+"/out", []byte("x"), 0o600); err != nil {
		return fmt.Errorf("fill the folder: %w", err)
	}
	reached("filled", f.Name())
	return errors.New("never stopped at " + stop)
}

func childSweeps(dir string) error {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return fmt.Errorf("open the root: %w", err)
	}
	all, err := Sweep(root, "run-", Options{})
	for _, f := range all {
		fmt.Fprintln(os.Stdout, f.Name, f.Held, f.Err) //nolint:forbidigo // the child answers the test on its stdout
	}
	return errors.Join(err, root.Close())
}

func childCmd(t *testing.T, args ...string) *exec.Cmd {
	t.Helper()
	exe, err := os.Executable()
	must(t, err)
	cmd := exec.CommandContext(t.Context(), exe, append([]string{childArg}, args...)...) //nolint:gosec // this test binary again, with the test's own arguments
	childtest.Mark(t, cmd)
	return cmd
}

// stopped starts a child that makes a folder in dir and waits at step. It answers the folder's
// name, and kill, which kills the child as the system does and waits for its end.
func stopped(t *testing.T, dir, step string) (name string, kill func()) {
	t.Helper()
	cmd := childCmd(t, "make", dir, step)
	var stderr strings.Builder
	cmd.Stderr = &stderr
	stdin, err := cmd.StdinPipe()
	must(t, err)
	stdout, err := cmd.StdoutPipe()
	must(t, err)
	must(t, cmd.Start())
	name, err = bufio.NewReader(stdout).ReadString('\n')
	if err != nil {
		_ = cmd.Wait()
		t.Fatalf("the child never reached %q: %v: %s", step, err, stderr.String())
	}
	return strings.TrimSuffix(name, "\n"), func() {
		must(t, cmd.Process.Kill())
		_ = cmd.Wait()
		_ = stdin.Close()
	}
}
