package treesum_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/birdtable/go-files/confine"
	"github.com/birdtable/go-files/treesum"
)

// What it costs when this fails: a program that pins a tree by a /-joined name works on Linux and
// macOS, and on Windows is refused by words that do not say what to pass.
func TestASlashJoinedNameIsRefusedWithTheFormToPass(t *testing.T) {
	t.Parallel()
	const words = "it is /-joined, and confine.Local gives this system's form to pass"
	dir := t.TempDir()
	plant(t, dir, "a/", "a/b/", "a/b/c/", "a/b/c/file text")
	root := rootAt(t, dir)
	if digest, _, err := treesum.Sum(root, "a/b/c", big()); !errors.Is(err, confine.ErrOutside) || !strings.Contains(err.Error(), words) {
		t.Errorf("Sum of a/b/c = %q, %v, and want ErrOutside, saying %q", digest, err, words)
	}
	name, err := confine.Local("a/b/c")
	if err != nil {
		t.Fatal(err)
	}
	if digest, _, err := treesum.Sum(root, name, big()); err != nil || digest == "" {
		t.Errorf("Sum of %s, as Local gives it = %q, %v, and want its digest", name, digest, err)
	}
}
