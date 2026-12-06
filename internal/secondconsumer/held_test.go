package secondconsumer_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/birdtable/go-files/trust/trusttest"
)

// fatals is a testing.TB that records what Fatal said in place of ending the test.
type fatals struct {
	testing.TB

	said []string
}

func (f *fatals) Helper()           {}
func (f *fatals) Fatal(args ...any) { f.said = append(f.said, fmt.Sprint(args...)) }

// The watcher's tests have no TestMain, so trusttest.First never ran in this process, as in any
// program whose TestMain leaves it out, and trusttest.Held fails the test that calls it, naming the
// step to add.
//
// What it costs when this fails: a program whose TestMain leaves First out is told by Held that its
// tests run on a plain token, and on a hosted runner's elevated Windows token a refusal that holds
// for every program passes in its tests, or Deny's test skips, with nothing said.
func TestHeldFailsAProgramsTestWhoseTestMainLeftFirstOut(t *testing.T) {
	t.Parallel()
	f := &fatals{TB: t}
	trusttest.Held(f)
	if len(f.said) != 1 || !strings.Contains(f.said[0], "trusttest.First") {
		t.Errorf("trusttest.Held in a test process where First never ran said %q, and want one failure that names trusttest.First", f.said)
	}
}
