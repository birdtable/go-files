package copyhook

import (
	"errors"
	"os"
	"strings"
	"testing"
)

// What it costs when this fails: filestest.CopyTree, before confine sets the copy, falls back to
// nothing and passes, or a second Set swaps another copy in for confine's, quietly.
func TestTheCopyIsSetOnceAndRefusedBeforeIt(t *testing.T) { //nolint:paralleltest // serial: sets the package's one copy, which the package's only test reads
	unset(t)
	if err := CopyTree(nil, nil); err == nil || !strings.Contains(err.Error(), "no copy that flushes nothing is set") {
		t.Fatalf("CopyTree before any Set: %v, and want it refused", err)
	}
	called := errors.New("the copy set")
	first := func(*os.Root, *os.Root) error { return called }
	if !Set(first) {
		t.Fatal("Set answered false")
	}
	if err := CopyTree(nil, nil); !errors.Is(err, called) {
		t.Fatalf("CopyTree after Set: %v, and want the copy set called", err)
	}
	for name, again := range map[string]func(*os.Root, *os.Root) error{"another copy": func(*os.Root, *os.Root) error { return nil }, "nil": nil} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("a second Set, of %s, did not panic", name)
				}
			}()
			Set(again)
		}()
		if err := CopyTree(nil, nil); !errors.Is(err, called) {
			t.Errorf("CopyTree after a second Set, of %s: %v, and want the first copy called", name, err)
		}
	}
}

// unset clears the package's one copy when the test that calls it ends, so each run of the test,
// under -count or -shuffle, starts as the first did, with no copy set: nothing else in this test
// binary sets one, as confine cannot be imported here. Only this package's tests can reach it: Set
// itself stays once only.
func unset(t *testing.T) {
	t.Helper()
	t.Cleanup(func() { unflushed = nil })
}
