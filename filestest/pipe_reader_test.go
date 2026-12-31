package filestest_test

import (
	"testing"
	"time"

	"github.com/birdtable/go-files/filestest"
)

// timed is a recorder of a test that has a deadline, as a *testing.T under go test -timeout has.
type timed struct {
	*recorder
	at time.Time
}

func (d timed) Deadline() (time.Time, bool) { return d.at, !d.at.IsZero() }

// A read of PipeReader's gives up before the test's deadline, and after its own bound where the test
// has none, on a T run with -timeout=0 as on a testing.TB that knows no deadline.
//
// What it costs when this fails: the test binary is ended at its deadline with every goroutine's
// stack, and no line says that the program never opened its pipe.
func TestPipeReaderGivesUpBeforeTheTestsDeadline(t *testing.T) {
	t.Parallel()
	r := &recorder{TB: t}
	at := time.Now().Add(time.Hour)
	if by := filestest.WaitsUntil(timed{r, at}, 24*time.Hour); !by.Before(at) || by.Before(at.Add(-7*time.Minute)) {
		t.Errorf("with a deadline an hour away a read waits until %v before it, and want a tenth of the hour", at.Sub(by))
	}
	for what, tb := range map[string]testing.TB{"no Deadline": r, "none set": timed{recorder: r}} {
		first := time.Now()
		by := filestest.WaitsUntil(tb, time.Hour)
		if by.Before(first.Add(time.Hour)) || by.After(time.Now().Add(time.Hour)) {
			t.Errorf("%s: a read waits until %v, and want its own hour from %v", what, by, first)
		}
	}
}
