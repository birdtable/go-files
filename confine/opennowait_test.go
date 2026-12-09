package confine_test

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/birdtable/go-files/confine"
)

// readNoWait is what OpenNoWait of name in root, read-only, reads, or a test error.
func readNoWait(t *testing.T, root *os.Root, name string) string {
	t.Helper()
	f, err := confine.OpenNoWait(root, name, os.O_RDONLY, 0)
	if err != nil {
		t.Errorf("OpenNoWait(%q): %v, and want it opened", name, err)
		return ""
	}
	defer f.Close()
	b, err := io.ReadAll(f)
	if err != nil {
		t.Errorf("read of %q: %v", name, err)
	}
	return string(b)
}

// refusedNoWait fails the test unless OpenNoWait of name in root, with flag, is refused matching
// ErrOutside.
func refusedNoWait(t *testing.T, root *os.Root, name string, flag int) {
	t.Helper()
	f, err := confine.OpenNoWait(root, name, flag, 0o600)
	if err == nil {
		_ = f.Close()
		t.Errorf("OpenNoWait(%q, %#x) opened %s, and want it refused", name, flag, f.Name())
		return
	}
	if !errors.Is(err, confine.ErrOutside) {
		t.Errorf("OpenNoWait(%q, %#x): %v, and want it to match ErrOutside", name, flag, err)
	}
}

// OpenNoWait follows a link that stays inside the root, to a file, to a folder on the way and
// through a chain, and reads what the link leads to, where Open refuses each of those links.
//
// What it costs when this fails: a program that keeps .env as a link to .env.local, inside its
// own tree, cannot read its settings through confine at all.
func TestOpenNoWaitFollowsALinkThatStaysInsideTheRoot(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, ".env.local"), []byte("KEY=1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "conf"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "conf", "app.toml"), []byte("port = 1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	confine.PlantLink(t, ".env.local", filepath.Join(dir, ".env"))
	confine.PlantLink(t, "conf", filepath.Join(dir, "settings"))
	confine.PlantLink(t, ".env", filepath.Join(dir, "chain"))
	root := openRoot(t, dir)

	for name, want := range map[string]string{
		".env":                                "KEY=1\n",
		filepath.Join("settings", "app.toml"): "port = 1\n",
		"chain":                               "KEY=1\n",
	} {
		if got := readNoWait(t, root, name); got != want {
			t.Errorf("OpenNoWait(%q) read %q, and want %q, what the link leads to", name, got, want)
		}
		if f, err := confine.Open(root, name, os.O_RDONLY, 0); err == nil {
			_ = f.Close()
			t.Errorf("Open(%q) opened through a link, and want it refused as ever", name)
		}
	}
}

// OpenNoWait refuses, matching ErrOutside, a link that leads outside the root by a relative
// target or an absolute one, and a name that climbs out, and a create through a link to a name
// outside makes nothing there.
//
// What it costs when this fails: a link planted in the tree reads or writes a file outside it,
// the key the program never meant to open among them.
func TestOpenNoWaitRefusesALinkThatLeadsOutsideTheRoot(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	dir := filepath.Join(base, "root")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	secret := filepath.Join(base, "secret")
	if err := os.WriteFile(secret, []byte("key"), 0o600); err != nil {
		t.Fatal(err)
	}
	confine.PlantLink(t, filepath.Join("..", "secret"), filepath.Join(dir, "up"))
	confine.PlantLink(t, secret, filepath.Join(dir, "abs"))
	confine.PlantLink(t, filepath.Join("..", "made"), filepath.Join(dir, "new"))
	root := openRoot(t, dir)

	for _, name := range []string{"up", "abs", filepath.Join("..", "secret")} {
		refusedNoWait(t, root, name, os.O_RDONLY)
		refusedNoWait(t, root, name, os.O_WRONLY|os.O_TRUNC)
	}
	refusedNoWait(t, root, "new", os.O_WRONLY|os.O_CREATE)
	if b, err := os.ReadFile(secret); err != nil || string(b) != "key" {
		t.Errorf("the file outside holds %q (%v) after the refusals, and want %q", b, err, "key")
	}
	if _, err := os.Lstat(filepath.Join(base, "made")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("a create through a link out left %v at its target, and want nothing there", err)
	}
}

// OpenNoWait refuses, matching ErrOutside, a chain of links whose every link but the last stays
// inside the root and whose last leads out, by a folder on the way or at the last name.
//
// What it costs when this fails: a check of the first link alone, which leads inside, lets the
// second carry the open out of the root.
func TestOpenNoWaitRefusesALinkChainThatEndsOutsideTheRoot(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	dir := filepath.Join(base, "root")
	if err := os.MkdirAll(filepath.Join(dir, "sub"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(base, "secret"), []byte("key"), 0o600); err != nil {
		t.Fatal(err)
	}
	confine.PlantLink(t, filepath.Join("..", "secret"), filepath.Join(dir, "second"))
	confine.PlantLink(t, "second", filepath.Join(dir, "first"))
	confine.PlantLink(t, filepath.Join("..", "..", "secret"), filepath.Join(dir, "sub", "out"))
	confine.PlantLink(t, "sub", filepath.Join(dir, "via"))
	confine.PlantLink(t, filepath.Join("via", "out"), filepath.Join(dir, "deep"))
	root := openRoot(t, dir)

	for _, name := range []string{"first", "deep", filepath.Join("via", "out")} {
		refusedNoWait(t, root, name, os.O_RDONLY)
	}
}

// OpenNoWait of a name that is not there, at the root and in a folder through a link inside it,
// answers an *fs.PathError of op open naming the name as given, in slash form, holding the
// system's error, so it matches fs.ErrNotExist and not ErrOutside.
//
// What it costs when this fails: a caller that tells a missing file from a refused one by
// errors.Is, or names the file from the error, reads os.Root's own error and its own words.
func TestOpenNoWaitAnswersAMissingNameAsAPathErrorOfThatName(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "conf"), 0o700); err != nil {
		t.Fatal(err)
	}
	confine.PlantLink(t, "conf", filepath.Join(dir, "settings"))
	root := openRoot(t, dir)

	for _, name := range []string{"missing", filepath.Join("settings", "missing")} {
		f, err := confine.OpenNoWait(root, name, os.O_RDONLY, 0)
		if f != nil {
			_ = f.Close()
		}
		var pe *fs.PathError
		switch {
		case !errors.As(err, &pe):
			t.Errorf("OpenNoWait(%q): %v, and want an *fs.PathError", name, err)
		case pe.Op != "open" || pe.Path != filepath.ToSlash(name):
			t.Errorf("OpenNoWait(%q): op %q, path %q, and want op open, path %q", name, pe.Op, pe.Path, filepath.ToSlash(name))
		case !errors.Is(err, fs.ErrNotExist) || errors.Is(err, confine.ErrOutside):
			t.Errorf("OpenNoWait(%q): %v, and want fs.ErrNotExist alone, not ErrOutside", name, err)
		}
	}
}

// OpenNoWait, Open and NoLinks of a name in a root already closed each answer an error matching
// fs.ErrClosed and not ErrOutside, on every system: a use after close is the caller's mistake, not
// a name that leads outside the folder.
//
// What it costs when this fails: a caller that reads ErrOutside as a link planted to lead out of
// the folder reports one, and refuses the name, for a root it closed itself.
func TestAClosedRootIsAnsweredAsClosedAndNotAsOutside(t *testing.T) {
	t.Parallel()
	root, _ := plainFolder(t)
	if err := root.Close(); err != nil {
		t.Fatal(err)
	}
	for what, open := range map[string]func(*os.Root, string, int, fs.FileMode) (*os.File, error){
		"OpenNoWait": confine.OpenNoWait, "Open": confine.Open,
	} {
		f, err := open(root, "beside.txt", os.O_RDONLY, 0)
		if f != nil {
			_ = f.Close()
		}
		if !errors.Is(err, fs.ErrClosed) || errors.Is(err, confine.ErrOutside) {
			t.Errorf("%s(beside.txt) on a closed root = %v, want fs.ErrClosed and not ErrOutside", what, err)
		}
	}
	if _, err := confine.NoLinks(root, "beside.txt"); !errors.Is(err, fs.ErrClosed) || errors.Is(err, confine.ErrOutside) {
		t.Errorf("NoLinks(beside.txt) on a closed root = %v, want fs.ErrClosed and not ErrOutside", err)
	}
}
