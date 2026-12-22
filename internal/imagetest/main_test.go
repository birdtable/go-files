package imagetest

import (
	"os"
	"testing"

	"github.com/birdtable/go-files/internal/childtest"
)

// TestMain runs the tests under childtest.Main, in the environment testkit.Main makes, so the run
// has a mark: an excused hold's line carries it, by which childtest spares that disk's helper, and
// a cleanup finds the run's own diskimages-helpers by it. GITHUB_ACTIONS and GO_FILES_HELD
// (HeldFile) are kept (TestTheTestMainKeepsTheHeldFileAndTheHostedRunnersVariable). A process the
// tests started that outlives them ends the run red.
func TestMain(m *testing.M) {
	code, err := childtest.Main(m, childtest.KeepHeld())
	if err != nil {
		panic(err)
	}
	os.Exit(code)
}

// What it costs when this fails: this package's own holds are excused by a line with no mark, so
// nobody can tell which run wrote it, childtest spares no helper by it, and a cleanup waits for no
// helper a make left (go-files' daily run 51063267958, macos-26-intel).
func TestTheRunHasAMark(t *testing.T) {
	t.Parallel()
	if childtest.RunMark() == "" {
		t.Error("the run has no mark while its tests run, and want childtest.Main's")
	}
}

// What it costs when this fails: testkit.Main clears both variables before the tests, so every hold
// storagekitd alone keeps fails this package's image test on a hosted runner, or its line is written
// nowhere.
func TestTheTestMainKeepsTheHeldFileAndTheHostedRunnersVariable(t *testing.T) {
	t.Parallel()
	Kept(t)
}
