package clone_test

import (
	"os"
	"testing"

	"github.com/birdtable/go-files/internal/childtest"
	"github.com/birdtable/go-files/internal/imagetest"
	"github.com/birdtable/go-files/internal/testtoken"
	"github.com/birdtable/go-testkit"
)

// TestMain starts the tests on a plain token (testtoken.First) from the environment testkit.Main
// makes: no variable of the person's or an agent's, and the home, temp and XDG_ folders beneath
// one removed after the run. GO_FILES_REFLINK, the reflink mount CI's Linux jobs make for the
// reflink row, and GITHUB_ACTIONS, by which that row knows a run is CI's and fails where the mount
// is unnamed, and GO_FILES_HELD (imagetest.HeldFile), the file CI's macOS jobs name for an
// excused disk image hold's line, are kept
// (TestTheTestMainKeepsTheHeldFileAndTheHostedRunnersVariable).
// An environment it cannot make, a token it cannot make plain, or one it
// cannot put back ends the run red, and so does a process the tests started that outlives them,
// as the Mac's hdiutil helper may (childtest.Main).
func TestMain(m *testing.M) {
	code, err := childtest.Main(m, testkit.Before(testtoken.First), testkit.Keep("GO_FILES_REFLINK", "GITHUB_ACTIONS", imagetest.HeldFile))
	if err != nil {
		panic(err)
	}
	os.Exit(code)
}

// What it costs when this fails: a test reads or writes the person's own home, temp folder or
// settings, or runs with an agent's or git's variables, and passes or fails on what the machine
// holds.
func TestTheTestsRunInAnEnvironmentOfTheirOwnOnAPlainToken(t *testing.T) {
	t.Parallel()
	testkit.Isolated(t)
	testtoken.Held(t)
}
