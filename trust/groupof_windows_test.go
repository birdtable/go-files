package trust

import (
	"os"
	"path/filepath"
	"testing"
)

// groupOfNilFails is whether GroupOf of a nil file answers an error: not on Windows, where it
// reads nothing for any file.
const groupOfNilFails = false

// GroupOf on Windows, which gives a file no gid, answers ok false and no error for an open file and
// folder, and reads nothing.
//
// What it costs when this fails: a program that checks a group where there is one takes a made-up
// gid on Windows as a file's group, or fails where it should go on without one.
func TestGroupOfAnswersNoGroupOnWindows(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "file"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	for _, name := range []string{".", "file"} {
		f, err := root.Open(name)
		if err != nil {
			t.Fatal(err)
		}
		gid, ok, err := GroupOf(f)
		f.Close()
		if gid != 0 || ok || err != nil {
			t.Errorf("GroupOf %q: %d, %v (%v), and want 0, false and no error", name, gid, ok, err)
		}
	}
}
