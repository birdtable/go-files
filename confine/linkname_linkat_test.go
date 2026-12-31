//go:build linux || darwin || freebsd

package confine_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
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
	if !slices.Equal(steps, []string{"target", "name", "made", "other"}) {
		t.Fatalf("the steps were %v, want target, name, made, other", steps)
	}
	if !errors.Is(err, confine.ErrChanged) || !strings.Contains(err.Error(), "third file") {
		t.Errorf("LinkName = %v, want an error matching ErrChanged that says a third file is there", err)
	}
	if got, err := os.ReadFile(filepath.Join(dir, "second")); err != nil || string(got) != "third\n" {
		t.Errorf("the name holds %q, %v, want the third file as it was", got, err)
	}
}

// Where the name LinkName made is gone when it is looked at, what is put there after that is left there
// with what it holds, and the error matches ErrChanged.
//
// What it costs when this fails: LinkName removes a file it never looked at, another program's only
// copy, at a name its own file no longer has.
func TestLinkNameLeavesAFilePutThereOnceTheNameItMadeWasGone(t *testing.T) {
	t.Parallel()
	root, dir := plainFolder(t)
	target, third, second := outsideFile(t), filepath.Join(dir, "third"), filepath.Join(dir, "second")
	if err := os.WriteFile(third, []byte("third\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var steps []string
	err := confine.LinkNameAt(root, target, "second", func(step string) {
		steps = append(steps, step)
		var err error
		switch step {
		case "made":
			err = os.Remove(second)
		case "other":
			err = os.Rename(third, second)
		}
		if err != nil {
			t.Error(err)
		}
	})
	if !slices.Equal(steps, []string{"target", "name", "made", "other"}) {
		t.Fatalf("the steps were %v, want target, name, made, other", steps)
	}
	if _, ok := errors.AsType[*os.LinkError](err); !ok || !errors.Is(err, confine.ErrChanged) {
		t.Errorf("LinkName = %v, want an *os.LinkError matching ErrChanged", err)
	}
	if got, err := os.ReadFile(second); err != nil || string(got) != "third\n" {
		t.Errorf("the name holds %q, %v, want the file put there as it was", got, err)
	}
}

// Where a look at the name LinkName made fails, the first look or the one before it is removed, the
// name is left there, and the error, the system's own, says so. The folder's search bit is taken
// away at the step before the look, and given back once the first look failed, so that the name could
// be removed. Root looks into the folder all the same, and that is logged.
//
// What it costs when this fails: LinkName removes a file it could not look at, or leaves a name and
// says nothing, and the caller takes the folder to be as it was.
func TestLinkNameSaysTheNameItCouldNotLookAtIsLeftThere(t *testing.T) {
	t.Parallel()
	for _, at := range []string{"made", "other"} {
		t.Run("the look after the step "+at, func(t *testing.T) {
			t.Parallel()
			root, dir := plainFolder(t)
			other, target := outsideFile(t), outsideFile(t)
			ran, shut := 0, false
			err := confine.LinkNameAt(root, target, "second", func(step string) {
				var err error
				if step == "name" && at == "other" {
					err = errors.Join(os.Remove(target), os.Link(other, target))
				}
				if step == "other" && at == "made" { // the look has failed: from here the name could be removed
					err = os.Chmod(dir, 0o700)
				}
				if step == at {
					ran++
					err = os.Chmod(dir, 0)
					_, look := os.Lstat(filepath.Join(dir, "second"))
					shut = errors.Is(look, fs.ErrPermission)
				}
				if err != nil {
					t.Error(err)
				}
			})
			if err := os.Chmod(dir, 0o700); err != nil {
				t.Fatal(err)
			}
			if ran != 1 {
				t.Fatalf("the step %s ran %d times, want once", at, ran)
			}
			if !shut {
				t.Log("this account looks into a folder with no search bit, so nothing fails the look")
				return
			}
			if !errors.Is(err, fs.ErrPermission) || !strings.Contains(err.Error(), "is left there") {
				t.Errorf("LinkName = %v, want the look's own refusal, saying the name is left there", err)
			}
			if got := errors.Is(err, confine.ErrChanged); got != (at == "other") {
				t.Errorf("LinkName = %v, which matches ErrChanged: %v, want that of another file at the target alone", err, got)
			}
			if got, err := os.ReadFile(filepath.Join(dir, "second")); err != nil || string(got) != "outside\n" {
				t.Errorf("the name holds %q, %v, want it left there", got, err)
			}
		})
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

// A pipe made at the target once LinkName looked at a regular file there is refused, though the system
// gives it the inode of the file removed: it matches fs.ErrInvalid then, and ErrChanged where the
// pipe's inode is another. Nothing is made. Up to 64 pipes are made in the target's folder, and one
// that has the old inode is the one put at the target. Which of the two it was is logged.
//
// What it costs when this fails: what TestLinkNameRefusesAPipe says, for whoever can write the
// target's folder at the right moment.
func TestLinkNameRefusesAPipePutAtTheTargetOnceItWasLookedAt(t *testing.T) {
	t.Parallel()
	root, dir := plainFolder(t)
	target := outsideFile(t)
	inode := func(path string) uint64 {
		var st unix.Stat_t
		if err := unix.Lstat(path, &st); err != nil {
			t.Fatal(err)
		}
		return st.Ino
	}
	ran, was, is := 0, inode(target), uint64(0)
	err := confine.LinkNameAt(root, target, "second", func(step string) {
		if step != "target" {
			return
		}
		ran++
		if err := os.Remove(target); err != nil {
			t.Fatal(err)
		}
		pipe := ""
		for i := 0; i < 64 && is != was; i++ {
			pipe = target + "." + strconv.Itoa(i)
			if err := unix.Mkfifo(pipe, 0o600); err != nil {
				t.Fatal(err)
			}
			is = inode(pipe)
		}
		if err := os.Rename(pipe, target); err != nil {
			t.Fatal(err)
		}
	})
	if ran != 1 {
		t.Fatalf("the step target ran %d times, want once", ran)
	}
	want, saw := confine.ErrChanged, "another inode than"
	if is == was {
		want, saw = fs.ErrInvalid, "the inode of"
	}
	t.Logf("the pipe has %s the file that was looked at", saw)
	if _, ok := errors.AsType[*os.LinkError](err); !ok || !errors.Is(err, want) {
		t.Errorf("LinkName of a pipe with %s the file looked at = %v, want an *os.LinkError matching %v", saw, err, want)
	}
	notThere(t, "after the refusal", filepath.Join(dir, "second"))
}
