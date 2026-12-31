package write

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

// An old file a reader holds open for a moment through os.Open, which does not share it for delete,
// is replaced once the reader lets go, as File's is, and the reader's handle read the old bytes.
//
// What it costs when this fails: a program that replaces a file another program reads fails
// whenever the reader has it open.
func TestReplaceWaitsOutAReaderThatHoldsTheOldFileForAMoment(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	file, fresh := filepath.Join(dir, "app.db"), filepath.Join(dir, "app.db.new")
	put0(t, file, "old")
	put0(t, fresh, "new")
	read := make(chan string, 1)
	held := false
	err := Replace(file, fresh, stepWith(func(at string) {
		if at != "written" {
			return
		}
		f, err := os.Open(file)
		if err != nil {
			t.Fatal(err)
		}
		held = true
		time.AfterFunc(20*time.Millisecond, func() {
			b, err := io.ReadAll(f)
			_ = f.Close()
			if err != nil {
				b = []byte(err.Error())
			}
			read <- string(b)
		})
	}))
	if !held {
		t.Fatal("the old file was never held")
	}
	if err != nil {
		t.Fatalf("an old file a reader held for a moment: %v, and want it replaced once let go", err)
	}
	if got := <-read; got != "old" {
		t.Errorf("the reader's handle read %q, and want the old bytes", got)
	}
	holds(t, file, "new")
	alone(t, dir, "app.db")
}

// A read-only new file is flushed and put in place, read-only still, and so is one put over a
// read-only old file; each keeps its own access list, and takes nothing of the old one's.
//
// What it costs when this fails: a file from a read-only tree cannot be put in place, loses its
// attribute on the way, or is opened to the accounts the old file's list let in.
func TestReplaceKeepsTheNewFilesListAndReadOnlyAttribute(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name     string
		old, new os.FileMode
	}{
		{"a read-only new file", 0o600, 0o400},
		{"a read-only old file", 0o400, 0o600},
		{"both read-only", 0o400, 0o400},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			file, fresh := filepath.Join(dir, "app"), filepath.Join(dir, "app.new")
			put0(t, file, "old")
			put0(t, fresh, "new")
			listed(t, file, "D:(A;;FA;;;WD)")
			listed(t, fresh, "D:(A;;FA;;;SY)(A;;FA;;;"+me(t)+")")
			for path, perm := range map[string]os.FileMode{file: c.old, fresh: c.new} {
				if err := os.Chmod(path, perm); err != nil {
					t.Fatal(err)
				}
			}
			t.Cleanup(func() { _ = os.Chmod(file, 0o600) })
			_, _, want := listOf(t, fresh)
			if err := Replace(file, fresh); err != nil {
				t.Fatal(err)
			}
			holds(t, file, "new")
			alone(t, dir, "app")
			if _, protected, got := listOf(t, file); !protected || !slices.Equal(got, want) {
				t.Errorf("the file in place: protected %v, list %+v; want the new file's own, %+v", protected, got, want)
			}
			if got, want := isReadOnly(t, file), c.new&0o200 == 0; got != want {
				t.Errorf("the file in place: read-only %v, and want %v, as the new file was", got, want)
			}
		})
	}
}

// Replace refuses a no-index volume before it moves anything: both files stay where they are.
//
// What it costs when this fails: on such a drive a file swapped in at the new file's name is taken
// as the one Replace looked at, and gets the name.
func TestReplaceRefusesANoIndexVolume(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	file, fresh := filepath.Join(dir, "app"), filepath.Join(dir, "app.new")
	put0(t, file, "old")
	put0(t, fresh, "new")
	if err := Replace(file, fresh, noFileIndex()); !errors.Is(err, ErrNoFileIndex) {
		t.Errorf("Replace on a no-index volume: %v, and want ErrNoFileIndex", err)
	}
	holds(t, file, "old")
	holds(t, fresh, "new")
	alone(t, dir, "app", "app.new")
}
