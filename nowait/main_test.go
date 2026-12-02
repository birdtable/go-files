package nowait_test

import (
	"errors"
	"fmt"
	"os"
	"syscall"
	"testing"

	"github.com/birdtable/go-files/internal/testtoken"
	"github.com/birdtable/go-files/nowait"
	"github.com/birdtable/go-testkit"
)

// TestMain runs this binary as a helper process (terminalHelper) when it is started so, and
// otherwise starts the tests on a plain token (testtoken.First) from the environment testkit.Main
// makes: no variable of the person's or an agent's, and the home, temp and XDG_ folders beneath
// one removed after the run. An environment it cannot make, a token it cannot make plain, or one
// it cannot put back ends the run red.
func TestMain(m *testing.M) {
	if len(os.Args) > 2 && os.Args[1] == terminalHelperArg {
		os.Exit(terminalHelper(os.Args[2]))
	}
	code, err := testkit.Main(m, testkit.Before(testtoken.First))
	if err != nil {
		panic(err)
	}
	os.Exit(code)
}

// terminalHelperArg starts this test binary as terminalHelper instead of its tests (TestMain).
const terminalHelperArg = "nowait-terminal-helper"

// terminalHelper reads the terminal at name through Read, in a process its test started as a
// session leader with no controlling terminal, and wants it refused with ErrNotRegular and the
// process still with no terminal after: /dev/tty, the process's own, fails to open with ENXIO. It
// says what it found on its stderr, and is the helper process's exit code.
func terminalHelper(name string) int {
	failed := 0
	if _, err := nowait.Read(name, 64); !errors.Is(err, nowait.ErrNotRegular) {
		fmt.Fprintf(os.Stderr, "Read of the terminal %s: %v, and want ErrNotRegular\n", name, err) //nolint:forbidigo // the helper says what it found on its stderr, which the test reads
		failed = 1
	}
	tty, err := os.OpenFile("/dev/tty", os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err == nil {
		tty.Close()
		fmt.Fprintf(os.Stderr, "/dev/tty opened after Read of %s, so the read made it this process's terminal, and want ENXIO\n", name) //nolint:forbidigo // as above
		return 1
	}
	if !errors.Is(err, syscall.ENXIO) {
		fmt.Fprintf(os.Stderr, "/dev/tty after Read of %s: %v, and want ENXIO\n", name, err) //nolint:forbidigo // as above
		return 1
	}
	return failed
}

// What it costs when this fails: a test reads or writes the person's own home, temp folder or
// settings, or runs with an agent's or git's variables, or on a token with the backup and restore
// privileges enabled, and passes or fails on what the machine holds.
func TestTheTestsRunInAnEnvironmentOfTheirOwnOnAPlainToken(t *testing.T) {
	t.Parallel()
	testkit.Isolated(t)
	testtoken.Held(t)
}
