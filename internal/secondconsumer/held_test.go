package secondconsumer_test

import (
	"context"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/birdtable/go-files/trust/trusttest"
	"github.com/birdtable/go-testkit"
)

// leftOut is the one word a rerun of this binary is given to start its tests as a program whose
// TestMain leaves trusttest.First out.
const leftOut = "first-left-out"

// heldSaid begins the line the rerun logs once trusttest.Held has failed its test, naming First.
const heldSaid = "trusttest.Held failed the program's test, naming trusttest.First"

// TestMain starts the watcher's tests on a plain token (trusttest.First, as any program's tests
// take it) from the environment testkit.Main makes: no variable of the person's or an agent's, and
// the home, temp and XDG_ folders beneath one removed after the run. A rerun of this binary given
// leftOut starts with no First, as a program whose TestMain leaves it out. An environment it
// cannot make, a token it cannot make plain, or one it cannot put back ends the run red.
func TestMain(m *testing.M) {
	opts := []testkit.Option{testkit.Before(trusttest.First)}
	if args, child := testkit.Helper(); !child || !slices.Equal(args, []string{leftOut}) {
		opts = nil
	}
	code, err := testkit.Main(m, opts...)
	if err != nil {
		panic(err)
	}
	os.Exit(code)
}

// What it costs when this fails: the watcher's tests read or write the person's own home, temp
// folder or settings, or run with an agent's or git's variables, or on a token with the backup and
// restore privileges enabled, where a refusal that holds for every program passes, or Deny's test
// skips, with nothing said.
func TestTheWatchersTestsRunInAnEnvironmentOfTheirOwnOnAPlainToken(t *testing.T) {
	t.Parallel()
	testkit.Isolated(t)
	trusttest.Held(t)
}

// fatals is a testing.TB that records what Fatal said in place of ending the test.
type fatals struct {
	testing.TB

	said []string
}

func (f *fatals) Helper()           {}
func (f *fatals) Fatal(args ...any) { f.said = append(f.said, fmt.Sprint(args...)) }

// TestTheHelperRunsOnlyWhenRerun is testkit.HelperTest: in a rerun given leftOut, whose TestMain
// ran no First, trusttest.Held fails the test that calls it once, naming trusttest.First, and the
// rerun says so by heldSaid; in a run go test started it does nothing.
func TestTheHelperRunsOnlyWhenRerun(t *testing.T) {
	t.Parallel()
	args, child := testkit.Helper()
	if !child {
		return
	}
	if !slices.Equal(args, []string{leftOut}) {
		t.Fatalf("the rerun was given %q, and knows only %q", args, leftOut)
	}
	f := &fatals{TB: t}
	trusttest.Held(f)
	if len(f.said) != 1 || !strings.Contains(f.said[0], "trusttest.First") {
		t.Fatalf("trusttest.Held in a test process where First never ran said %q, and want one failure that names trusttest.First", f.said)
	}
	t.Logf("%s: %q", heldSaid, f.said[0]) // Rerun runs the child with -test.v, so its parent reads this
}

// A rerun of the watcher's test binary whose TestMain leaves trusttest.First out, as any program's
// may, has trusttest.Held fail the test that calls it, naming the step to add. The watcher's own
// run takes First, so the rerun is the program that left it out.
//
// What it costs when this fails: a program whose TestMain leaves First out is told by Held that its
// tests run on a plain token, and on a hosted runner's elevated Windows token a refusal that holds
// for every program passes in its tests, or Deny's test skips, with nothing said.
func TestHeldFailsAProgramsTestWhoseTestMainLeftFirstOut(t *testing.T) {
	t.Parallel()
	ctx, stop := context.WithTimeout(t.Context(), time.Minute)
	defer stop()
	code, out, err := testkit.Rerun(ctx, 1<<16, leftOut)
	if err != nil || code != 0 || !strings.Contains(string(out), heldSaid) {
		t.Errorf("the rerun with First left out: code %d, %v, and want 0 and its line %q; it printed:\n%s", code, err, heldSaid, out)
	}
}
