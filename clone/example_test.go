package clone_test

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"

	"github.com/birdtable/go-files/clone"
)

// A program makes a working copy of a folder: a clone where the file system clones, which copies no
// file's data, and its own copy where Tree says it cannot.
//
//nolint:forbidigo // cli.errors.3: an Example's output is its stdout, which go test compares with the Output line
func ExampleTree() {
	dir, err := os.MkdirTemp("", "clone-example-")
	if err != nil {
		log.Fatal(err)
	}
	defer os.RemoveAll(dir) //nolint:errcheck // the example's own folder; what is left in it is the temp folder's
	src, dst := filepath.Join(dir, "project"), filepath.Join(dir, "work")
	if err := os.Mkdir(src, 0o700); err != nil {
		log.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "notes.txt"), []byte("hello\n"), 0o600); err != nil {
		log.Fatal(err)
	}

	err = clone.Tree(context.Background(), src, dst)
	if errors.Is(err, clone.ErrNoClone) {
		// Not a clone here: ext4, NTFS, two volumes. Copy instead.
		err = os.CopyFS(dst, os.DirFS(src))
	}
	if err != nil {
		log.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(dst, "notes.txt"))
	if err != nil {
		log.Fatal(err)
	}
	fmt.Print(string(b))
	// Output: hello
}
