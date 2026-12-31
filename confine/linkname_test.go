//go:build linux || darwin || freebsd || windows

package confine_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/birdtable/go-files/confine"
)

// notThere fails the test where anything is at path.
func notThere(t *testing.T, what, path string) {
	t.Helper()
	if _, err := os.Lstat(path); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("%s: %s is there: %v", what, path, err)
	}
}

// LinkName gives the file a second name, at the root's top and below a folder: both names are one
// file, what is written by one is read by the other, and it is no symbolic link.
//
// What it costs when this fails: a program that keeps a file by a second name keeps a copy, which
// takes the space again and goes stale, or a link that dangles once the first name is removed.
func TestLinkNameGivesTheFileASecondName(t *testing.T) {
	t.Parallel()
	root, dir := plainFolder(t)
	target := filepath.Join(dir, "deep", "a.txt")
	for _, at := range []string{"second", filepath.Join("real", "second")} {
		if err := confine.LinkName(root, target, at); err != nil {
			t.Fatalf("LinkName(%s) = %v", at, err)
		}
		first, err := os.Lstat(target)
		if err != nil {
			t.Fatal(err)
		}
		second, err := os.Lstat(filepath.Join(dir, at))
		if err != nil || !second.Mode().IsRegular() || !os.SameFile(first, second) {
			t.Errorf("%s is %v, %v, and want the very file at %s", at, second, err, target)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "second"), []byte("written by the second name\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(target); err != nil || string(got) != "written by the second name\n" {
		t.Errorf("the first name holds %q, %v, and want what the second was written", got, err)
	}
}

// LinkName refuses, matching ErrOutside, a name that is not clean and below the root, and one
// through a link in its folder, naming that link. A name already there, a file, a folder or a link,
// is fs.ErrExist and stays as it was. Nothing is made.
//
// What it costs when this fails: a name from a flag or a file puts a file of the caller's outside
// the folder a program keeps, or through a link a repository committed; or what was there is lost.
func TestLinkNameRefusesANameOutsideTheRootOrOneThatIsThere(t *testing.T) {
	t.Parallel()
	root, dir := folder(t)
	target := filepath.Join(dir, "deep", "a.txt")
	sep := string(filepath.Separator)
	for _, at := range []string{"", ".", "..", filepath.Join("..", "out"), filepath.Join(dir, "out"), "a" + sep + ".." + sep + "out", "out" + sep} {
		if err := confine.LinkName(root, target, at); !errors.Is(err, confine.ErrOutside) {
			t.Errorf("LinkName(%q) = %v, want ErrOutside", at, err)
		}
	}
	for at, link := range map[string]string{filepath.Join("state", "second"): "state", filepath.Join("deep", "via", "second"): "deep/via"} {
		refusedAt(t, "LinkName("+at+")", confine.LinkName(root, target, at), link)
	}
	for _, at := range []string{"state", "dangling", "beside.txt", "real"} {
		before, err := os.Lstat(filepath.Join(dir, at))
		if err != nil {
			t.Fatal(err)
		}
		err = confine.LinkName(root, target, at)
		if pe, ok := errors.AsType[*fs.PathError](err); !ok || !errors.Is(err, fs.ErrExist) || pe.Path != at {
			t.Errorf("LinkName(%s) = %v, want fs.ErrExist naming it", at, err)
		}
		if after, err := os.Lstat(filepath.Join(dir, at)); err != nil || !os.SameFile(before, after) || before.Mode() != after.Mode() {
			t.Errorf("%s is %v, %v, want it as it was", at, after, err)
		}
	}
	unchanged(t, dir)
	for _, gone := range []string{filepath.Join(filepath.Dir(dir), "out"), filepath.Join(dir, "out"), filepath.Join(dir, "real", "second")} {
		notThere(t, "after the refusals", gone)
	}
}

// LinkName refuses a target that is relative, unclean, a folder, a file's fork, or a link at its
// last name, to a file or to nothing, with an *os.LinkError matching fs.ErrInvalid, and a missing
// one with fs.ErrNotExist. Nothing is made, and no link is followed.
//
// What it costs when this fails: a link another account put at the name gives the program's folder
// a second name of a file that account chose, which the program then keeps, serves or writes.
func TestLinkNameRefusesATargetThatIsNotAPlainFile(t *testing.T) {
	t.Parallel()
	root, dir := folder(t)
	sep := string(filepath.Separator)
	confine.PlantLink(t, outsideFile(t), filepath.Join(dir, "to-file"))
	for target, want := range map[string]error{
		"beside.txt": fs.ErrInvalid,
		dir + sep + "deep" + sep + ".." + sep + "beside.txt":    fs.ErrInvalid,
		dir + sep + "beside.txt" + sep:                          fs.ErrInvalid,
		filepath.Join(dir, "beside.txt", "..namedfork", "rsrc"): fs.ErrInvalid,
		filepath.Join(dir, "real"):                              fs.ErrInvalid,
		filepath.Join(dir, "state"):                             fs.ErrInvalid,
		filepath.Join(dir, "to-file"):                           fs.ErrInvalid,
		filepath.Join(dir, "dangling"):                          fs.ErrInvalid,
		filepath.Join(dir, "gone"):                              fs.ErrNotExist,
	} {
		err := confine.LinkName(root, target, "second")
		if _, ok := errors.AsType[*os.LinkError](err); !ok || !errors.Is(err, want) {
			t.Errorf("LinkName(%q) = %v, want an *os.LinkError matching %v", target, err, want)
		}
		notThere(t, "after LinkName of "+target, filepath.Join(dir, "second"))
	}
	unchanged(t, dir)
}

// Once LinkName has given a file its second name, the calls its doc names refuse the file by either
// name: Open to write, RenameNoReplace and RenameExchange, where this system has them.
//
// What it costs when this fails: a caller reads in the doc that the file is refused from then on,
// and a write by one name changes what the other keeps.
func TestAFileLinkNameNamedIsRefusedByTheCallsThatTakeOneName(t *testing.T) {
	t.Parallel()
	root, dir := plainFolder(t)
	if err := confine.LinkName(root, filepath.Join(dir, "beside.txt"), "second"); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"beside.txt", "second"} {
		f, err := confine.Open(root, name, os.O_WRONLY, 0)
		if err == nil {
			_ = f.Close()
		}
		refusedAt(t, "Open to write "+name, err, name)
		if err := confine.RenameNoReplace(root, name, "moved"); !errors.Is(err, confine.ErrOutside) && !errors.Is(err, errors.ErrUnsupported) {
			t.Errorf("RenameNoReplace(%s) = %v, want it refused", name, err)
		}
		if err := confine.RenameExchange(root, name, filepath.Join("deep", "a.txt")); !errors.Is(err, confine.ErrOutside) && !errors.Is(err, errors.ErrUnsupported) {
			t.Errorf("RenameExchange(%s) = %v, want it refused", name, err)
		}
	}
	unchanged(t, dir)
}
