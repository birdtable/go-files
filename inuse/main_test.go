package inuse_test

import (
	"fmt"
	"io"
	"os"
	"testing"

	"github.com/birdtable/go-files/internal/childtest"
	"github.com/birdtable/go-files/internal/testtoken"
	"github.com/birdtable/go-testkit"
)

// helperArg starts this test binary as a helper that holds a file: the argument after it is the
// file's path, or "" for a helper that only runs.
const helperArg = "inuse-helper"

// TestMain runs the helper, or the tests on a plain token (testtoken.First) from the environment
// testkit.Main makes: no variable of the person's or an agent's, and the home, temp and XDG_
// folders beneath one removed after the run. An environment it cannot make, a token it cannot make
// plain, or one it cannot put back ends the run red, and so does a process the tests started that
// outlives them (childtest.Main).
func TestMain(m *testing.M) {
	if len(os.Args) == 3 && os.Args[1] == helperArg {
		if err := hold(os.Args[2]); err != nil {
			fmt.Fprintln(os.Stderr, err) //nolint:forbidigo // the helper process says why it failed on its stderr, which the test hands on
			os.Exit(1)
		}
		os.Exit(0)
	}
	code, err := childtest.Main(m, testkit.Before(testtoken.First))
	if err != nil {
		panic(err)
	}
	os.Exit(code)
}

// hold opens the file at path, unless it is "", says "ready" on stdout, and keeps the file open
// until stdin ends.
//
//nolint:wrapcheck // go.errors.2: the helper prints the system's error as it is
func hold(path string) error {
	if path != "" {
		f, err := os.Open(path)
		if err != nil {
			return err
		}
		defer func() { _ = f.Close() }()
	}
	if _, err := os.Stdout.WriteString("ready\n"); err != nil { //nolint:forbidigo // the helper says it is ready on its stdout, the pipe the test reads
		return err
	}
	_, err := io.Copy(io.Discard, os.Stdin)
	return err
}

// What it costs when this fails: a test reads or writes the person's own home, temp folder or
// settings, or runs with an agent's or git's variables, or on a token with the backup and restore
// privileges enabled, and passes or fails on what the machine holds.
func TestTheTestsRunInAnEnvironmentOfTheirOwnOnAPlainToken(t *testing.T) {
	t.Parallel()
	testkit.Isolated(t)
	testtoken.Held(t)
}
