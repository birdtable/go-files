package update_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec" //nolint:depguard // cli.process.1: the tests start this test binary again as the second process that changes the file; the module has no runner
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/birdtable/go-files/internal/childtest"
	"github.com/birdtable/go-files/lock"
	"github.com/birdtable/go-files/nowait"
	"github.com/birdtable/go-files/update"
	"github.com/birdtable/go-files/write"
)

// Two processes that each add one item to the file a hundred times, at once, leave the file with
// all two hundred, each process's in the order it added them.
//
// What it costs when this fails: two runs of a program that change one file at once lose each
// other's changes, as a read, a change and a write with no lock over all three does.
func TestTwoProcessesEachAddingAHundredItemsLeaveAllTwoHundred(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "list.json")
	var starts []io.WriteCloser
	var cmds []*exec.Cmd
	var stderrs []*bytes.Buffer
	for _, tag := range []string{"a", "b"} {
		exe, err := os.Executable()
		if err != nil {
			t.Fatal(err)
		}
		cmd := exec.CommandContext(t.Context(), exe, helperArg, path, tag, "100") //nolint:gosec // this test binary again, with the test's own arguments
		childtest.Mark(t, cmd)
		stderr := new(bytes.Buffer)
		cmd.Stderr = stderr
		in, err := cmd.StdinPipe()
		if err != nil {
			t.Fatal(err)
		}
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = in.Close(); _ = cmd.Wait() })
		starts, cmds, stderrs = append(starts, in), append(cmds, cmd), append(stderrs, stderr)
	}
	for _, in := range starts {
		if _, err := io.WriteString(in, "go\n"); err != nil {
			t.Fatal(err)
		}
	}
	for i, cmd := range cmds {
		if err := cmd.Wait(); err != nil {
			t.Fatalf("helper %d: %v, %s", i, err, stderrs[i])
		}
	}
	got := readList(t, path)
	if len(got.Items) != 200 {
		t.Fatalf("%d items, and want 200: %q", len(got.Items), got.Items)
	}
	next := map[string]int{}
	for _, item := range got.Items {
		tag, n, _ := strings.Cut(item, " ")
		if want := fmt.Sprint(next[tag]); n != want {
			t.Fatalf("item %q, and want %s %s next: %q", item, tag, want, got.Items)
		}
		next[tag]++
	}
}

// A change that answers false writes nothing: the file keeps its bytes, its modification time and
// its identity, and a missing file is not made. JSON answers false.
//
// What it costs when this fails: every call rewrites the file, though nothing changed, so a
// watcher of the file wakes for nothing and a file another program reads is replaced under it.
func TestAChangeThatAnswersFalseWritesNothing(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := filepath.Join(dir, "list.json")
	old := []byte(`{"items": ["kept"]}`)
	if err := os.WriteFile(path, old, 0o600); err != nil {
		t.Fatal(err)
	}
	then := time.Now().Add(-time.Hour).Truncate(time.Second)
	if err := os.Chtimes(path, then, then); err != nil {
		t.Fatal(err)
	}
	before, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	var seen list
	wrote, err := update.JSON(t.Context(), path, func(l *list) (bool, error) {
		seen = *l
		l.Items = append(l.Items, "dropped")
		return false, nil
	})
	if wrote || err != nil || len(seen.Items) != 1 || seen.Items[0] != "kept" {
		t.Fatalf("%v, %v, and the change saw %q: want false, no error and [kept]", wrote, err, seen.Items)
	}
	after, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if !after.ModTime().Equal(before.ModTime()) || !os.SameFile(before, after) {
		t.Fatalf("the file was written: modified %v, and was %v, the same file %v", after.ModTime(), before.ModTime(), os.SameFile(before, after))
	}
	assertBytes(t, path, old)
	missing := filepath.Join(dir, "missing.json")
	if wrote, err := update.JSON(t.Context(), missing, func(*list) (bool, error) { return false, nil }); wrote || err != nil {
		t.Fatalf("%v, %v, and want false and no error", wrote, err)
	}
	if _, err := os.Lstat(missing); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("a missing file was made, or %v", err)
	}
}

// An error from change is answered as it is, the same value, equal by ==, with false, and the file
// keeps its bytes, though change changed the value and answered true.
//
// What it costs when this fails: a change that failed halfway is written as if it were done, or a
// caller that compares the error, or switches on it, reads its own stop as a failure.
func TestAChangesErrorIsAnsweredAndNothingIsWritten(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "list.json")
	old := []byte("{\"items\": [\"kept\"]}\n")
	if err := os.WriteFile(path, old, 0o600); err != nil {
		t.Fatal(err)
	}
	failed := errors.New("the change failed")
	wrote, err := update.JSON(t.Context(), path, func(l *list) (bool, error) {
		l.Items = nil
		return true, failed
	})
	if wrote || err != failed { //nolint:errorlint // the change's error is answered as it is, not wrapped
		t.Fatalf("%v, %v, and want false and the change's error itself", wrote, err)
	}
	assertBytes(t, path, old)
}

// An empty path, a setting never set, is refused matching fs.ErrInvalid, change is not called,
// and nothing is made: no lock file or note beside the working directory, which an empty path
// made absolute would name.
//
// What it costs when this fails: a program whose path was never set takes a lock named for the
// working directory in the folder above it, removes what is at its note's name there, and is
// told of a folder it never named.
func TestAnEmptyPathIsRefusedAndNothingIsMade(t *testing.T) {
	t.Parallel()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	called := false
	wrote, err := update.JSON(t.Context(), "", func(*list) (bool, error) {
		called = true
		return true, nil
	})
	if wrote || called || !errors.Is(err, fs.ErrInvalid) {
		t.Fatalf("%v, change called %v, %v, and want false, no call and fs.ErrInvalid", wrote, called, err)
	}
	for _, made := range []string{wd + ".lock", wd + ".holder"} {
		if _, err := os.Lstat(made); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("%s was made, or %v", made, err)
		}
	}
}

// A folder at the path is refused by the read, as it is: the *fs.PathError nowait.Read answers,
// matching nowait.ErrNotRegular, change is not called, and the lock file is made beside the folder
// first, as the doc says.
//
// What it costs when this fails: a caller that asserts the read's *fs.PathError, as nowait.Read
// documents it, finds another type, or the doc's word on the lock file made first is not so.
func TestAFolderAtThePathIsTheReadsOwnRefusal(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "list.json")
	if err := os.Mkdir(path, 0o700); err != nil {
		t.Fatal(err)
	}
	called := false
	wrote, err := update.JSON(t.Context(), path, func(*list) (bool, error) {
		called = true
		return true, nil
	})
	pe, ok := err.(*fs.PathError) //nolint:errorlint // the read's refusal is answered as it is, not wrapped
	if wrote || called || !ok || pe.Path != path || !errors.Is(err, nowait.ErrNotRegular) {
		t.Fatalf("%v, change called %v, %#v, and want false, no call and the read's *fs.PathError naming %s", wrote, called, err, path)
	}
	if _, err := os.Lstat(path + ".lock"); err != nil {
		t.Fatalf("the lock file is not made beside the folder: %v", err)
	}
}

// A file that is not one JSON value a T holds, empty, white space alone, cut short, not JSON, null,
// a value T cannot hold or with a second value after its first, is refused with ErrTorn and the
// path named, change is not called, and the file keeps its bytes.
//
// What it costs when this fails: a file a crash or another writer tore reads as empty, or as half
// of what it held, and the next write replaces what it held with what the change made of that.
func TestATornFileIsRefusedByItsPathAndNothingIsWritten(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	for i, torn := range []string{"", " \n", `{"items": ["a"`, "items: [a]", `{"items": []} {"items": []}`, `{"items": []}]`, "null", " null\n", "[]", `{"items": 5}`} {
		path := filepath.Join(dir, fmt.Sprintf("torn%d.json", i))
		if err := os.WriteFile(path, []byte(torn), 0o600); err != nil {
			t.Fatal(err)
		}
		called := false
		wrote, err := update.JSON(t.Context(), path, func(*list) (bool, error) {
			called = true
			return true, nil
		})
		if wrote || called || !errors.Is(err, update.ErrTorn) || !strings.Contains(err.Error(), path) {
			t.Errorf("%q: %v, change called %v, %v, and want false, no call and ErrTorn naming %s", torn, wrote, called, err, path)
		}
		assertBytes(t, path, []byte(torn))
	}
}

// JSON waiting for a lock another holder keeps fails once its context ends, with the context's
// error and lock.Held, and calls no change and writes nothing. The context is ended before the
// call, as lock.Wait always tries once.
//
// What it costs when this fails: a program waits for ever on a holder that never lets go, or
// changes the file while another holds the lock.
func TestAContextThatEndsWhileAnotherHoldsTheLockIsAnswered(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "list.json")
	l, err := lock.Take(path+".lock", "")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Release()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	called := false
	wrote, err := update.JSON(ctx, path, func(*list) (bool, error) {
		called = true
		return true, nil
	})
	if wrote || called || !errors.Is(err, context.Canceled) || !lock.IsHeld(err) {
		t.Fatalf("%v, change called %v, %v, and want false, no call, the context's error and Held", wrote, called, err)
	}
	if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the file was made, or %v", err)
	}
}

// A panic in change goes on up to JSON's caller, nothing is written, and the lock is let go, so
// the next Take of it wins.
//
// What it costs when this fails: a program that recovers a panic finds the lock held by itself,
// and every later change of the file waits for ever.
func TestAPanicInChangeLetsTheLockGoAndWritesNothing(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "list.json")
	old := []byte("{\"items\": [\"kept\"]}\n")
	if err := os.WriteFile(path, old, 0o600); err != nil {
		t.Fatal(err)
	}
	got := func() (got any) {
		defer func() { got = recover() }()
		_, _ = update.JSON(t.Context(), path, func(l *list) (bool, error) {
			l.Items = nil
			panic("the change panicked")
		})
		return nil
	}()
	if got != "the change panicked" {
		t.Fatalf("recovered %v, and want the change's panic", got)
	}
	assertBytes(t, path, old)
	l, err := lock.Take(path+".lock", "")
	if err != nil {
		t.Fatalf("the lock was not let go: %v", err)
	}
	if err := l.Release(); err != nil {
		t.Fatal(err)
	}
}

// A missing file is T's zero value, and a change that answers true makes it: the value indented by
// two spaces with a newline after it. JSON answers true, and leaves the lock file at <path>.lock
// and no note at <path>.holder.
//
// What it costs when this fails: a program's first run cannot make its file, or makes one another
// program's reader does not read the same way.
func TestAMissingFileIsTheZeroValueAndAChangeMakesIt(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "list.json")
	var seen *list
	wrote, err := update.JSON(t.Context(), path, func(l *list) (bool, error) {
		seen = new(list)
		*seen = *l
		l.Items = append(l.Items, "first")
		return true, nil
	})
	if !wrote || err != nil || seen == nil || seen.Items != nil {
		t.Fatalf("%v, %v, and the change saw %+v: want true, no error and the zero value", wrote, err, seen)
	}
	assertBytes(t, path, []byte("{\n  \"items\": [\n    \"first\"\n  ]\n}\n"))
	if _, err := os.Lstat(path + ".lock"); err != nil {
		t.Fatalf("the lock file is not left beside the file: %v", err)
	}
	if _, err := os.Lstat(path + ".holder"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("a note was left, or %v", err)
	}
}

// A field of the file that T does not hold is read without an error and is not in the file JSON
// writes: only what T holds is kept.
//
// What it costs when this fails: an older program refuses a file a newer one wrote, or the doc's
// word that it drops what it does not hold is not so, and a program that trusts the file to keep a
// newer program's fields loses them without being told.
func TestAFieldTheTypeDoesNotHoldIsReadAndDroppedAtTheWrite(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "list.json")
	if err := os.WriteFile(path, []byte(`{"items": ["a"], "newer": true}`), 0o600); err != nil {
		t.Fatal(err)
	}
	wrote, err := update.JSON(t.Context(), path, func(l *list) (bool, error) {
		l.Items = append(l.Items, "b")
		return true, nil
	})
	if !wrote || err != nil {
		t.Fatalf("%v, %v, and want true and no error", wrote, err)
	}
	assertBytes(t, path, []byte("{\n  \"items\": [\n    \"a\",\n    \"b\"\n  ]\n}\n"))
}

// The write takes the options JSON is handed: write.Check sees the file to be written, and its
// error is JSON's, with false, and the file keeps its bytes.
//
// What it costs when this fails: a program's mode, owner or check is not applied to the file JSON
// writes, and the file is written as write.File's defaults have it.
func TestTheWriteTakesTheOptionsItIsHanded(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "list.json")
	old := []byte("{\"items\": [\"kept\"]}\n")
	if err := os.WriteFile(path, old, 0o600); err != nil {
		t.Fatal(err)
	}
	refused := errors.New("the check refused it")
	var checked []byte
	wrote, err := update.JSON(t.Context(), path, func(l *list) (bool, error) {
		l.Items = append(l.Items, "new")
		return true, nil
	}, write.Check(func(f *os.File) error {
		var err error
		checked, err = io.ReadAll(f)
		return errors.Join(err, refused)
	}))
	if wrote || !errors.Is(err, refused) {
		t.Fatalf("%v, %v, and want false and the check's error", wrote, err)
	}
	if want := "{\n  \"items\": [\n    \"kept\",\n    \"new\"\n  ]\n}\n"; string(checked) != want {
		t.Fatalf("the check read %q, and want %q", checked, want)
	}
	assertBytes(t, path, old)
}

// readList decodes the file at path, failing the test where it cannot.
func readList(t *testing.T, path string) list {
	t.Helper()
	var l list
	_, err := update.JSON(t.Context(), path, func(got *list) (bool, error) {
		l = *got
		return false, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return l
}

// assertBytes fails the test unless the file at path holds want.
func assertBytes(t *testing.T, path string, want []byte) {
	t.Helper()
	got, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(got, want) {
		t.Fatalf("%s holds %q, %v, and want %q", path, got, err, want)
	}
}
