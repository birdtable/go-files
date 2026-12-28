package rerun

import (
	"os"
	"testing"

	"github.com/birdtable/go-testkit"
)

// TestMain runs the tests in the environment testkit.Main makes. One it cannot make, or cannot put
// back, ends the run red.
func TestMain(m *testing.M) {
	code, err := testkit.Main(m)
	if err != nil {
		panic(err)
	}
	os.Exit(code)
}
