package trust_test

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
// one removed after the run. CI, by which the Windows cases that need an elevated process know a
// run is CI's and fail where it is not elevated, GITHUB_ACTIONS, by which a disk image hold
// storagekitd alone keeps is excused on a hosted runner, and GO_FILES_HELD (imagetest.HeldFile),
// the file CI's macOS jobs name for that hold's line, are kept
// (TestTheTestMainKeepsTheHeldFileAndTheHostedRunnersVariable). An environment it cannot make, a token it
// cannot make plain, or one it cannot put back ends the run red, and so does a process the tests
// started that outlives them (childtest.Main).
func TestMain(m *testing.M) {
	code, err := childtest.Main(m, testkit.Before(testtoken.First), testkit.Keep("CI", "GITHUB_ACTIONS", imagetest.HeldFile))
	if err != nil {
		panic(err)
	}
	os.Exit(code)
}

// What it costs when this fails: a test reads or writes the person's own home, temp folder or
// settings, or runs with an agent's or git's variables, or on a token with the backup and restore
// privileges enabled, and passes or fails on what the machine holds.
func TestTheTestsRunInAnEnvironmentOfTheirOwnOnAPlainToken(t *testing.T) {
	t.Parallel()
	testkit.Isolated(t)
	testtoken.Held(t)
}
