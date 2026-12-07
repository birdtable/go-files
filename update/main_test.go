package update_test

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"strconv"
	"testing"

	"github.com/birdtable/go-files/internal/childtest"
	"github.com/birdtable/go-files/internal/testtoken"
	"github.com/birdtable/go-files/update"
	"github.com/birdtable/go-testkit"
)

// helperArg starts this test binary as a helper process instead of its tests (TestMain): a second
// process that changes the file the test changes.
const helperArg = "update-helper"

// TestMain runs this binary as a helper process (helper) when it is started so, and otherwise
// starts the tests on a plain token (testtoken.First) from the environment testkit.Main makes:
// no variable of the person's or an agent's, and the home, temp and XDG_ folders beneath one
// removed after the run. An environment it cannot make, a token it cannot make plain, or one it
// cannot put back ends the run red, and so does a process the tests started that outlives them
// (childtest.Main).
func TestMain(m *testing.M) {
	if len(os.Args) == 5 && os.Args[1] == helperArg {
		os.Exit(helper(os.Args[2], os.Args[3], os.Args[4]))
	}
	code, err := childtest.Main(m, testkit.Before(testtoken.First))
	if err != nil {
		panic(err)
	}
	os.Exit(code)
}

// helper adds n items to the list in the file at path, one JSON call each, each item its tag and
// its count, once a line comes on its stdin, so two helpers the test starts begin together. It is
// the helper's exit code, and says why it failed on its stderr.
func helper(path, tag, n string) int {
	count, err := strconv.Atoi(n)
	if err == nil {
		_, err = bufio.NewReader(os.Stdin).ReadString('\n')
	}
	for i := 0; err == nil && i < count; i++ {
		_, err = update.JSON(context.Background(), path, func(l *list) (bool, error) {
			l.Items = append(l.Items, fmt.Sprintf("%s %d", tag, i))
			return true, nil
		})
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err) //nolint:forbidigo // the helper process says why it failed on its stderr, which the test reads
		return 1
	}
	return 0
}

// list is the file the tests change: a list of items, each added by one change.
type list struct {
	Items []string `json:"items"`
}

// What it costs when this fails: a test reads or writes the person's own home, temp folder or
// settings, or runs with an agent's or git's variables, or on a token with the backup and restore
// privileges enabled, and passes or fails on what the machine holds.
func TestTheTestsRunInAnEnvironmentOfTheirOwnOnAPlainToken(t *testing.T) {
	t.Parallel()
	testkit.Isolated(t)
	testtoken.Held(t)
}
