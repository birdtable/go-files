package write

import (
	"crypto/sha256"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// rootAt opens dir as an os.Root, closed when the test ends.
func rootAt(t *testing.T, dir string) *os.Root {
	t.Helper()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = root.Close() })
	return root
}

// RemoveIn removes a file that holds what the caller wrote, and leaves one that holds anything
// else, or is gone, refused with ErrChanged.
//
// What it costs when this fails: a roll-back removes a file a person changed since the run made it,
// or keeps one the run made and was told it removed.
func TestRemoveInRemovesAFileOnlyWhileItHoldsTheDigest(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	root := rootAt(t, dir)
	put0(t, filepath.Join(dir, "made"), "edited")
	if err := RemoveIn(root, "made", sha256.Sum256([]byte("written"))); !errors.Is(err, ErrChanged) {
		t.Errorf("a changed file: %v, and want ErrChanged", err)
	}
	holds(t, filepath.Join(dir, "made"), "edited")
	if err := RemoveIn(root, "gone", sha256.Sum256(nil)); !errors.Is(err, ErrChanged) || !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a file that is not there: %v, and want ErrChanged with fs.ErrNotExist", err)
	}
	if err := RemoveIn(root, "made", sha256.Sum256([]byte("edited"))); err != nil {
		t.Errorf("a file that holds the digest: %v", err)
	}
	put0(t, filepath.Join(dir, "quick"), "q")
	if err := RemoveIn(root, "quick", sha256.Sum256([]byte("q")), NoSync()); err != nil {
		t.Errorf("NoSync: %v", err)
	}
	alone(t, dir)
}

// RemoveIn removes a plain file alone: a link at the name, whose target holds the digest, and a
// folder are refused, not as ErrChanged, and stay.
//
// What it costs when this fails: a roll-back follows a link a person put at the name and removes
// what it leads to, or takes a folder for the file.
func TestRemoveInRefusesALinkOrAFolderAtTheName(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	root := rootAt(t, dir)
	put0(t, filepath.Join(dir, "target"), "same")
	plantLink(t, "target", filepath.Join(dir, "link"))
	if err := os.Mkdir(filepath.Join(dir, "folder"), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"link", "folder"} {
		if err := RemoveIn(root, name, sha256.Sum256([]byte("same"))); err == nil || errors.Is(err, ErrChanged) {
			t.Errorf("a %s at the name: %v, and want a refusal that is not ErrChanged", name, err)
		}
	}
	holds(t, filepath.Join(dir, "target"), "same")
	alone(t, dir, "folder", "link", "target")
}

// RemoveIn refuses a name that leads out of its root with the os package's own error.
//
// What it costs when this fails: a name from a journal ("../../etc/x") removes a file outside the
// folder the program gave.
func TestRemoveInRefusesANameOutOfItsRoot(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	inner := filepath.Join(dir, "in")
	if err := os.Mkdir(inner, 0o700); err != nil {
		t.Fatal(err)
	}
	put0(t, filepath.Join(dir, "out"), "x")
	err := RemoveIn(rootAt(t, inner), filepath.Join("..", "out"), sha256.Sum256([]byte("x")))
	if err == nil || !strings.Contains(err.Error(), "path escapes from parent") {
		t.Errorf("a name out of the root: %v, and want the os package's path escapes from parent", err)
	}
	alone(t, dir, "in", "out")
}

// RemoveIn takes NoSync alone: every other Option is refused, matching fs.ErrInvalid, and the file
// stays.
//
// What it costs when this fails: a caller passes an option it reads as doing something, and it
// is dropped without a word.
func TestRemoveInRefusesEveryOptionButNoSync(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	root := rootAt(t, dir)
	put0(t, filepath.Join(dir, "made"), "w")
	sum := sha256.Sum256([]byte("w"))
	for name, opt := range map[string]Option{"Mode": Mode(0o600), "Shared": Shared(), "KeepMode": KeepMode(), "KeepOwner": KeepOwner(),
		"Owner": Owner(0, 0), "NoReplace": NoReplace(), "Gone": Gone(), "Runnable": Runnable(), "IfHolds": IfHolds(sum),
		"Check": Check(func(*os.File) error { return nil })} {
		if err := RemoveIn(root, "made", sum, opt); !errors.Is(err, fs.ErrInvalid) {
			t.Errorf("%s: %v, and want a refusal matching fs.ErrInvalid", name, err)
		}
	}
	holds(t, filepath.Join(dir, "made"), "w")
}

// A folder that cannot be flushed after the removal fails RemoveIn with ErrNotDurable, the file
// removed; NoSync flushes nothing, so it cannot fail so.
//
// What it costs when this fails: a roll-back told it failed runs again over a name now free, or one
// told it held takes a power cut that brings the file back.
func TestRemoveInSaysAFolderNotFlushed(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	root := rootAt(t, dir)
	broke := errors.New("flush refused")
	fail := syncWith(func(*os.Root, string) error { return broke })
	put0(t, filepath.Join(dir, "made"), "w")
	if err := RemoveIn(root, "made", sha256.Sum256([]byte("w")), fail); !errors.Is(err, ErrNotDurable) || !errors.Is(err, broke) {
		t.Errorf("a refused flush: %v, and want ErrNotDurable with its cause", err)
	}
	put0(t, filepath.Join(dir, "again"), "w")
	if err := RemoveIn(root, "again", sha256.Sum256([]byte("w")), fail, NoSync()); err != nil {
		t.Errorf("NoSync flushed: %v", err)
	}
	alone(t, dir)
}

// swapAtHashed has RemoveIn remove "made", which holds "w", while the seam renames "other" ("o")
// over it once the name was hashed, and answers the folder, RemoveIn's error and the rename's.
func swapAtHashed(t *testing.T) (dir string, err, swap error) {
	t.Helper()
	dir = t.TempDir()
	made, other := filepath.Join(dir, "made"), filepath.Join(dir, "other")
	put0(t, made, "w")
	put0(t, other, "o")
	err = RemoveIn(rootAt(t, dir), "made", sha256.Sum256([]byte("w")), stepWith(func(at string) {
		if at == "hashed" {
			swap = os.Rename(other, made)
		}
	}))
	return dir, err, swap
}

// writeAtHashed has RemoveIn remove "made", which holds "w", while a descriptor opened before the
// call writes "X" over it once the name was hashed, again until the file's time moves past the
// time it had, and answers the folder, RemoveIn's error and the write's. Where RemoveIn's open is
// refused, the seam is never reached and nothing is written.
func writeAtHashed(t *testing.T) (dir string, err, wrote error) {
	t.Helper()
	dir = t.TempDir()
	made := filepath.Join(dir, "made")
	put0(t, made, "w")
	w, err := os.OpenFile(made, os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = w.Close() })
	err = RemoveIn(rootAt(t, dir), "made", sha256.Sum256([]byte("w")), stepWith(func(at string) {
		if at != "hashed" {
			return
		}
		was, err := os.Stat(made)
		for end := time.Now().Add(5 * time.Second); err == nil; {
			var is fs.FileInfo
			if _, err = w.WriteAt([]byte("X"), 0); err == nil {
				is, err = os.Stat(made)
			}
			switch {
			case err == nil && !is.ModTime().Equal(was.ModTime()):
				return
			case err == nil && time.Now().After(end):
				err = errors.New("the file's time did not move in 5s of writes")
			}
		}
		wrote = err
	}))
	return dir, err, wrote
}
