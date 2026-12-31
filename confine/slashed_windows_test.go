package confine_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/birdtable/go-files/confine"
)

// On Windows a /-joined name that Local takes is refused, as every name not in the system's form is,
// and the refusal says that Local gives the form to pass, which is then taken. A name Local refuses
// too is refused with no such words.
//
// What it costs when this fails: a caller that joins names by / passes on Linux and macOS, is
// refused on Windows by words that name no cause, and looks for a link or a climb that is not
// there; or one whose name climbs is sent to Local, which refuses it too.
func TestASlashJoinedNameIsRefusedWithTheFormToPass(t *testing.T) {
	t.Parallel()
	const words = "it is /-joined, and confine.Local gives this system's form to pass"
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "a", "b"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "a", "b", "c"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	root := openRoot(t, dir)
	for _, c := range []struct {
		name  string
		words bool
	}{{"a/b/c", true}, {"a/../b", false}, {"a//b", false}, {"C:x", false}, {`\\?\C:\x`, false}, {"a/CON", false}} {
		_, err := confine.NoLinks(root, c.name)
		if !errors.Is(err, confine.ErrOutside) || strings.Contains(err.Error(), words) != c.words {
			t.Errorf("NoLinks(%q): %v, and want ErrOutside, saying %q: %t", c.name, err, words, c.words)
		}
	}
	target := filepath.Join(dir, "a", "b")
	for _, c := range []struct {
		call, op string
		err      error
	}{
		{"Remove", "remove", confine.Remove(root, "a/b/c")},
		{"RemoveAll", "remove", confine.RemoveAll(root, "a/b/c")},
		{"RemoveAllOwned", "remove", confine.RemoveAllOwned(root, "a/b/c")},
		{"RenameNoReplace from", "rename", confine.RenameNoReplace(root, "a/b/c", "d")},
		{"RenameNoReplace to", "rename", confine.RenameNoReplace(root, "a", "d/e")},
		{"RenameEntry from", "rename", confine.RenameEntry(root, "a/b/c", "d")},
		{"RenameEntry to", "rename", confine.RenameEntry(root, "a", "d/e")},
		{"RenameExchange", "rename", confine.RenameExchange(root, "a/b/c", "a")},
		{"LinkFolder", "link", confine.LinkFolder(root, target, "a/l")},
		{"LinkFile", "link", confine.LinkFile(root, filepath.Join(target, "c"), "a/l")},
		{"LinkName", "link", confine.LinkName(root, filepath.Join(target, "c"), "a/l")},
	} {
		pe, ok := errors.AsType[*os.PathError](c.err)
		if !ok || pe.Op != c.op || !errors.Is(c.err, confine.ErrOutside) || !strings.Contains(c.err.Error(), words) {
			t.Errorf("%s of a /-joined name: %v, and want ErrOutside of op %s, saying %q", c.call, c.err, c.op, words)
		}
	}
	name, err := confine.Local("a/b/c")
	if err != nil {
		t.Fatal(err)
	}
	if fi, err := confine.NoLinks(root, name); err != nil || fi == nil {
		t.Errorf("NoLinks(%q), as Local gives it: %v, %v, and want the file", name, fi, err)
	}
}
