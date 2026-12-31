package confine_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/birdtable/go-files/confine"
)

// On Windows the file LinkName looked at is the one given the name, though another file is put at
// the target just before: the name is made on the file's own handle.
//
// What it costs when this fails: whoever can write the target's folder has the program take in a
// file they chose under a name the program trusts, in place of the one it looked at.
func TestOnWindowsLinkNameNamesTheFileItLookedAt(t *testing.T) {
	t.Parallel()
	for _, at := range []string{"target", "name"} {
		root, dir := plainFolder(t)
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
			if err := os.Rename(target, target+".aside"); err != nil {
				t.Error(err)
			}
			if err := os.WriteFile(target, []byte("another\n"), 0o644); err != nil {
				t.Error(err)
			}
		})
		if err != nil || ran != 1 {
			t.Errorf("LinkName with another file put there at %s = %v, the step run %d times, want nil and once", at, err, ran)
		}
		if got, err := os.ReadFile(filepath.Join(dir, "second")); err != nil || string(got) != "looked at\n" {
			t.Errorf("the name made at %s holds %q, %v, want the file looked at", at, got, err)
		}
	}
}

// On Windows LinkName refuses, matching fs.ErrInvalid, a target with a component that ends in a dot
// or a space, which Win32 strips, and one that names a file's stream, though each opens the file.
// Nothing is made.
//
// What it costs when this fails: a caller that judged one name by its spelling links another file.
func TestOnWindowsLinkNameRefusesATargetWin32ReadsAsAnother(t *testing.T) {
	t.Parallel()
	root, dir := plainFolder(t)
	plain := filepath.Join(dir, "beside.txt")
	for _, target := range []string{plain + ".", plain + " ", filepath.Join(dir, "deep.") + `\a.txt`, plain + ":stream", plain + "::$DATA"} {
		err := confine.LinkName(root, target, "second")
		if _, ok := errors.AsType[*os.LinkError](err); !ok || !errors.Is(err, fs.ErrInvalid) {
			t.Errorf("LinkName(%q) = %v, want an *os.LinkError matching fs.ErrInvalid", target, err)
		}
		notThere(t, "after LinkName of "+target, filepath.Join(dir, "second"))
	}
	unchanged(t, dir)
}
