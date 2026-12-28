package fusetest

import (
	"os"
	"testing"

	"github.com/birdtable/go-files/internal/childtest"
)

// TestMain runs the tests in the environment testkit.Main makes, and fails a run a child outlives. It
// runs again in each run again too, whose environment is environ's.
func TestMain(m *testing.M) {
	code, err := childtest.Main(m)
	if err != nil {
		panic(err)
	}
	os.Exit(code)
}
