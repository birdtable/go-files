package confine_test

import (
	"bufio"
	"errors"
	"io/fs"
	"os"
	"strings"
	"testing"

	"github.com/birdtable/go-files/confine"
)

// TestResolveViaRefusesAnAutomountPointWithNothingMountedOnItThenPasses holds ResolveVia at the
// automount point GO_FILES_AUTOMOUNT names, which CI's Linux jobs make. With nothing mounted on it
// yet, the walk's look reads the trigger and going in opens what that mounts, so the first call is
// refused with ErrChanged; the second, the mount now up, answers the point. Where it is mounted
// already, as in a repeated run, only the second call is held.
func TestResolveViaRefusesAnAutomountPointWithNothingMountedOnItThenPasses(t *testing.T) {
	point := os.Getenv("GO_FILES_AUTOMOUNT")
	if point == "" {
		t.Skip("GO_FILES_AUTOMOUNT names no automount point; CI's Linux jobs make one")
	}
	nop := func(string, fs.FileInfo) error { return nil }
	if mounts := mountsAt(t, point); mounts == 1 {
		if _, err := confine.ResolveVia(point, nop); !errors.Is(err, confine.ErrChanged) {
			t.Errorf("ResolveVia of %s, an automount point with nothing mounted on it: %v, want ErrChanged", point, err)
		}
	} else {
		t.Logf("%s holds %d mounts, so something is mounted on it already: only the second call is held", point, mounts)
	}
	if got, err := confine.ResolveVia(point, nop); err != nil || got != point {
		t.Errorf("ResolveVia of %s, its mount now up = %q, %v, want its own name", point, got, err)
	}
}

// mountsAt counts the mounts on point in /proc/self/mountinfo: 1 for an automount trigger with
// nothing mounted on it, 2 once it is mounted. Reading it mounts nothing. No mount there fails.
func mountsAt(t *testing.T, point string) int {
	t.Helper()
	f, err := os.Open("/proc/self/mountinfo")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	n := 0
	lines := bufio.NewScanner(f)
	for lines.Scan() {
		if fields := strings.Fields(lines.Text()); len(fields) > 4 && fields[4] == point {
			n++
		}
	}
	if err := lines.Err(); err != nil {
		t.Fatal(err)
	}
	if n == 0 {
		t.Fatalf("%s, which GO_FILES_AUTOMOUNT names, is no mount point", point)
	}
	return n
}
