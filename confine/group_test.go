package confine

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// noGroup is a name no group has on any system the tests run on.
const noGroup = "go-files-no-such-group"

// MkdirGroup refuses, with fs.ErrInvalid, a perm other than 0o750 and 0o710, and the name ".",
// before it looks the group up or makes anything: the group named is one no group has, and the
// refusal does not match fs.ErrNotExist.
//
// What it costs when this fails: a folder for one group is made open to every account (0o755) or
// written by the group (0o770), and a socket or secret put in it is reached by more than the group.
func TestMkdirGroupRefusesAModeOtherThanTheTwoBeforeAnythingIsMade(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	root := rootAt(t, dir)
	for _, perm := range []fs.FileMode{0, 0o700, 0o711, 0o740, 0o751, 0o755, 0o770, 0o777, 0o750 | fs.ModeSetgid, 0o710 | fs.ModeSticky, 0o750 | fs.ModeDir} {
		r, err := MkdirGroup(root, "a", noGroup, perm)
		if err == nil {
			r.Close()
		}
		if !errors.Is(err, fs.ErrInvalid) || errors.Is(err, fs.ErrNotExist) {
			t.Errorf("MkdirGroup with the mode %v: %v, and want fs.ErrInvalid before the group is looked up", perm, err)
		}
	}
	r, err := MkdirGroup(root, ".", noGroup, 0o750)
	if err == nil {
		r.Close()
	}
	if !errors.Is(err, fs.ErrInvalid) || errors.Is(err, fs.ErrNotExist) {
		t.Errorf("MkdirGroup of .: %v, and want fs.ErrInvalid before the group is looked up", err)
	}
	if names := namesIn(dir); len(names) != 0 {
		t.Errorf("the root holds %q after the refusals, and want nothing made", names)
	}
}

// MkdirGroup refuses a name no group has, matching fs.ErrNotExist, and a group this account is not
// in, matching fs.ErrPermission, each naming the group, before anything is made.
//
// What it costs when this fails: a typo in a group's name is not caught, or a folder is given to a
// group this account is not in, with the kernel's refusal its only line on Unix, and on Windows,
// where nothing else refuses it, listed for that group.
func TestMkdirGroupRefusesAnUnknownNameAndAGroupThisAccountIsNotIn(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	root := rootAt(t, dir)
	r, err := MkdirGroup(root, "a", noGroup, 0o750)
	if err == nil {
		r.Close()
	}
	if !errors.Is(err, fs.ErrNotExist) || !strings.Contains(fmt.Sprint(err), noGroup) {
		t.Errorf("MkdirGroup for %q, the name of no group: %v, and want fs.ErrNotExist naming it", noGroup, err)
	}
	if out := outsideGroup(t); out != "" {
		for _, perm := range []fs.FileMode{0o750, 0o710} {
			r, err := MkdirGroup(root, filepath.Join("a", "b"), out, perm)
			if err == nil {
				r.Close()
			}
			if !errors.Is(err, fs.ErrPermission) || !strings.Contains(fmt.Sprint(err), out) {
				t.Errorf("MkdirGroup for %q, a group this account is not in, %v: %v, and want fs.ErrPermission naming it", out, perm, err)
			}
		}
	}
	if names := namesIn(dir); len(names) != 0 {
		t.Errorf("the root holds %q after the refusals, and want nothing made", names)
	}
}

// MkdirGroup gives each folder it makes the group and perm, exactly, takes a folder above that was
// there as it is and changes nothing of it, and takes the last folder again where it is as the
// first call made it.
//
// What it costs when this fails: a folder between the root and the last is made the owner's alone
// or open to all, so the group reaches nothing or every account reaches it, or a folder of the
// caller's above is given to the group.
func TestMkdirGroupGivesEachFolderItMakesTheGroupAndItsMode(t *testing.T) {
	t.Parallel()
	g := heldGroup(t)
	if g == "" {
		return
	}
	dir := t.TempDir()
	above := filepath.Join(dir, "a")
	if err := os.Mkdir(above, 0o755); err != nil {
		t.Fatal(err)
	}
	was := stateOf(t, above)
	root := rootAt(t, dir)
	for _, perm := range []fs.FileMode{0o750, 0o710} {
		mid := filepath.Join("a", fmt.Sprintf("%o", perm))
		for range 2 { // the second call finds every folder there, the last as the first call made it
			r, err := MkdirGroup(root, filepath.Join(mid, "last"), g, perm)
			if err != nil {
				t.Fatalf("MkdirGroup for %q, %v: %v, and want it made", g, perm, err)
			}
			r.Close()
		}
		wantGrouped(t, filepath.Join(dir, mid), g, perm)
		wantGrouped(t, filepath.Join(dir, mid, "last"), g, perm)
	}
	if got := stateOf(t, above); got != was {
		t.Errorf("the folder above, there already, is %s now, and was %s", got, was)
	}
}

// MkdirGroup refuses, with ErrOutside, a last folder there already that is not as it makes one, a
// folder Mkdir made and one MkdirGroup made with the other perm, and leaves each as it was.
//
// What it costs when this fails: a folder the caller keeps private, or one an earlier run made for
// another use, is opened to the group by a later call, or answered as the group's folder though the
// group cannot reach it, or reaches more than the caller asked.
func TestMkdirGroupRefusesALastFolderNotAsItMakesOneAndLeavesIt(t *testing.T) {
	t.Parallel()
	g := heldGroup(t)
	if g == "" {
		return
	}
	dir := t.TempDir()
	root := rootAt(t, dir)
	r, err := Mkdir(root, "private", 0o750)
	if err != nil {
		t.Fatal(err)
	}
	r.Close()
	if r, err = MkdirGroup(root, "other", g, 0o750); err != nil {
		t.Fatal(err)
	}
	r.Close()
	for name, perm := range map[string]fs.FileMode{"private": 0o750, "other": 0o710} {
		was := stateOf(t, filepath.Join(dir, name))
		r, err := MkdirGroup(root, name, g, perm)
		if err == nil {
			r.Close()
		}
		if !errors.Is(err, ErrOutside) {
			t.Errorf("MkdirGroup of %s, there already and not as it makes one for %v: %v, and want ErrOutside", name, perm, err)
		}
		if got := stateOf(t, filepath.Join(dir, name)); got != was {
			t.Errorf("%s is %s after the refusal, and was %s", name, got, was)
		}
	}
}

// inCI is whether the run is CI's (GITHUB_ACTIONS=true), where a row that finds nothing to hold
// fails: CI's runners have what each row needs.
func inCI() bool {
	return os.Getenv("GITHUB_ACTIONS") == "true" //nolint:forbidigo // cli.config.3: whether the run is CI's, kept by TestMain
}

// noneFound fails t in CI, whose runners have what, and elsewhere logs that the row shows nothing:
// a skip fails the run (tests.admission.5).
func noneFound(t *testing.T, what string) {
	t.Helper()
	if inCI() {
		t.Fatalf("found no %s on a CI runner, which has one", what)
	}
	t.Logf("found no %s here, so the row shows nothing", what)
}
