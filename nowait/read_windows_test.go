package nowait_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/birdtable/go-files/nowait"
)

// Read on Windows reads a file at a path of 300 characters or more, as os.Open, its open in
// v0.25.1, reads one: its open passes a long path by the \\?\ form. On build 15063 and later, as
// CI's runners are, Go's runtime marks the process long-path aware and the system opens a long
// path with no prefix, so TestOpenFolderOpensALongPathWhereTheProcessIsNotLongPathAware in
// internal/winapi, which clears that mark, holds the prefix.
//
// What it costs when this fails: a program whose state file sits deep in a folder tree, as a
// package cache or a checkout puts one, has it refused by Read and by update.JSON, which read it in
// v0.25.1.
func TestReadReadsAFileAtAPathOf300Characters(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	for len(dir) < 290 {
		dir = filepath.Join(dir, "a-folder-of-a-long-path")
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "state.json")
	if len(path) < 300 {
		t.Fatalf("the path is %d characters, and the row wants 300 or more", len(path))
	}
	if err := os.WriteFile(path, []byte(`{"n":1}`), 0o600); err != nil {
		t.Fatal(err)
	}
	b, err := nowait.Read(path, 1<<20)
	if err != nil || string(b) != `{"n":1}` {
		t.Errorf("Read of a path of %d characters: %q, %v, and want its bytes", len(path), b, err)
	}
}
