//go:build linux || darwin || freebsd

package confine_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"golang.org/x/sys/unix" //nolint:depguard // arch.ports.24: confine is the platform library that holds each system's calls, and its test makes a pipe by them

	"github.com/birdtable/go-files/confine"
)

// A file, or a link, put at the target after LinkName looked at it is given no second name: where
// it is there before the open it is refused by the open, and where it comes just before the name is
// made, the name made is looked at, found to be another file, and removed. Each error matches
// ErrChanged, and nothing is at the name.
//
// What it costs when this fails: whoever can write the target's folder has the program take in a
// file they chose under a name the program trusts, in place of the one it looked at.
func TestLinkNameRemovesTheNameOfAnotherFilePutAtTheTarget(t *testing.T) {
	t.Parallel()
	for _, at := range []string{"target", "name"} {
		for _, kind := range []string{"a file", "a link"} {
			t.Run(kind+" at the step "+at, func(t *testing.T) {
				t.Parallel()
				root, dir := plainFolder(t)
				other := outsideFile(t)
				target := filepath.Join(t.TempDir(), "target")
				if err := os.WriteFile(target, []byte("looked at\n"), 0o644); err != nil {
					t.Fatal(err)
				}
				ran := 0
				err := confine.LinkNameAt(root, target, "second", func(step string) {
					if step != at {
						return
					}
					ran++
					if err := os.Remove(target); err != nil {
						t.Error(err)
					}
					put := os.Link
					if kind == "a link" {
						put = os.Symlink
					}
					if err := put(other, target); err != nil {
						t.Error(err)
					}
				})
				if ran != 1 {
					t.Fatalf("the step %s ran %d times, want once", at, ran)
				}
				if _, ok := errors.AsType[*os.LinkError](err); !ok || !errors.Is(err, confine.ErrChanged) {
					t.Errorf("LinkName = %v, want an *os.LinkError matching ErrChanged", err)
				}
				notThere(t, "after the refusal", filepath.Join(dir, "second"))
				if got, err := os.ReadFile(other); err != nil || string(got) != "outside\n" {
					t.Errorf("the other file holds %q, %v, want it as it was", got, err)
				}
				unchanged(t, dir)
			})
		}
	}
}

// A file another program put over the name LinkName made, once that was seen to be the wrong file, is
// left there with what it holds, and the error, matching ErrChanged, says so.
//
// What it costs when this fails: LinkName, undoing its own name, removes a file that is another
// program's only copy.
func TestLinkNameLeavesAThirdFilePutAtTheNameItMade(t *testing.T) {
	t.Parallel()
	root, dir := plainFolder(t)
	other, target, third := outsideFile(t), filepath.Join(t.TempDir(), "target"), filepath.Join(dir, "third")
	for path, body := range map[string]string{target: "looked at\n", third: "third\n"} {
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	var steps []string
	err := confine.LinkNameAt(root, target, "second", func(step string) {
		steps = append(steps, step)
		var err error
		switch step {
		case "name":
			err = errors.Join(os.Remove(target), os.Link(other, target))
		case "other":
			err = os.Rename(third, filepath.Join(dir, "second"))
		}
		if err != nil {
			t.Error(err)
		}
	})
	if !slices.Equal(steps, []string{"target", "name", "other"}) {
		t.Fatalf("the steps were %v, want target, name, other", steps)
	}
	if !errors.Is(err, confine.ErrChanged) || !strings.Contains(err.Error(), "third file") {
		t.Errorf("LinkName = %v, want an error matching ErrChanged that says a third file is there", err)
	}
	if got, err := os.ReadFile(filepath.Join(dir, "second")); err != nil || string(got) != "third\n" {
		t.Errorf("the name holds %q, %v, want the third file as it was", got, err)
	}
}

// A pipe at the target is refused as no regular file, matching fs.ErrInvalid, by the look and with
// no open: the step past the look is not reached. Nothing is made.
//
// What it costs when this fails: a pipe stands in the program's folder where it keeps files, and the
// next reader of it waits for ever.
func TestLinkNameRefusesAPipe(t *testing.T) {
	t.Parallel()
	root, dir := plainFolder(t)
	pipe := filepath.Join(t.TempDir(), "pipe")
	if err := unix.Mkfifo(pipe, 0o600); err != nil {
		t.Fatal(err)
	}
	err := confine.LinkNameAt(root, pipe, "second", func(step string) { t.Errorf("the step %s was reached", step) })
	if _, ok := errors.AsType[*os.LinkError](err); !ok || !errors.Is(err, fs.ErrInvalid) {
		t.Errorf("LinkName(a pipe) = %v, want an *os.LinkError matching fs.ErrInvalid", err)
	}
	notThere(t, "after the refusal", filepath.Join(dir, "second"))
}
