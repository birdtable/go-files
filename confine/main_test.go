package confine_test

import (
	"os"
	"testing"

	"github.com/birdtable/go-files/internal/childtest"
	"github.com/birdtable/go-files/internal/imagetest"
	"github.com/birdtable/go-files/internal/testtoken"
	"github.com/birdtable/go-testkit"
)

// TestMain runs this binary as a helper process (freshHelper) when it is started so, and otherwise
// starts the tests on a plain token (testtoken.First) from the environment testkit.Main makes:
// no variable of the person's or an agent's, and the home, temp and XDG_ folders beneath one
// removed after the run. GO_FILES_AUTOMOUNT, the automount point CI's Linux jobs make for
// ResolveVia's row and name, GO_FILES_GROUP_ROW, the folder, group and two accounts they make for
// MkdirGroup's row, and GITHUB_ACTIONS, by which those rows know a run is CI's and fail where
// theirs is unnamed, and GO_FILES_HELD (imagetest.HeldFile), the file CI's macOS jobs name for
// an excused disk image hold's line, are kept
// (TestTheTestMainKeepsTheHeldFileAndTheHostedRunnersVariable). An environment it cannot make, a token it cannot make plain, or
// one it cannot put back ends the run red, and so does a process the tests started that outlives
// them (childtest.Main).
func TestMain(m *testing.M) {
	if len(os.Args) > 3 && os.Args[1] == freshHelperArg {
		os.Exit(freshHelper(os.Args[2], os.Args[3]))
	}
	code, err := childtest.Main(m, testkit.Before(testtoken.First), testkit.Keep("GO_FILES_AUTOMOUNT", "GO_FILES_GROUP_ROW", "GITHUB_ACTIONS", imagetest.HeldFile))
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
