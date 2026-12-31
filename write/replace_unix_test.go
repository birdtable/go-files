//go:build !windows

package write

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The new file keeps the mode it has, and takes nothing of the old one's.
//
// What it costs when this fails: a file made private is opened to others by the one it replaces, or
// a program loses its execute bit as it is put in place.
func TestReplaceKeepsTheNewFilesMode(t *testing.T) {
	t.Parallel()
	for _, perm := range []os.FileMode{0o400, 0o600, 0o644, 0o755} {
		dir := t.TempDir()
		file, fresh := filepath.Join(dir, "app"), filepath.Join(dir, "app.new")
		put0(t, file, "old")
		put0(t, fresh, "new")
		if err := os.Chmod(file, 0o640); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(fresh, perm); err != nil {
			t.Fatal(err)
		}
		if err := Replace(file, fresh); err != nil {
			t.Fatalf("a new file of the mode %v: %v", perm, err)
		}
		holds(t, file, "new")
		permIs(t, file, perm)
	}
}

// A pipe at either name is refused at once, with no writer and with one that holds it, and is not
// waited on. Both names stay.
//
// What it costs when this fails: a program that replaces a file waits for ever on a pipe another
// put at its name, or takes the pipe's name away.
func TestReplaceRefusesAPipeAndDoesNotWait(t *testing.T) {
	t.Parallel()
	for _, at := range []string{"app", "app.new"} {
		for _, pipe := range []string{at, at + ".held"} {
			dir := t.TempDir()
			file, fresh := filepath.Join(dir, "app"), filepath.Join(dir, "app.new")
			put0(t, file, "old")
			put0(t, fresh, "new")
			if err := os.Remove(filepath.Join(dir, at)); err != nil {
				t.Fatal(err)
			}
			mkfifo(t, filepath.Join(dir, at))
			if at == "app" {
				file = filepath.Join(dir, pipe)
			} else {
				fresh = filepath.Join(dir, pipe)
			}
			before := kinds(t, dir)
			err := Replace(file, fresh)
			if err == nil || !strings.Contains(err.Error(), "not a plain file") {
				t.Errorf("Replace with the pipe %s is %v, and want it refused as not a plain file", pipe, err)
			}
			if after := kinds(t, dir); after != before {
				t.Errorf("the refusal left %s, and want %s", after, before)
			}
		}
	}
}

// kinds is each name in dir and what kind it is, opening none.
func kinds(t *testing.T, dir string) string {
	t.Helper()
	var all []string
	for _, name := range namesIn(t, dir) {
		fi, err := os.Lstat(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		all = append(all, name+" "+fi.Mode().String())
	}
	return strings.Join(all, ", ")
}
