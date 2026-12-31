//go:build linux || darwin || windows

package confine

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// plantKind makes the entry at path: a file, a link to other.txt, or a folder that holds a file.
func plantKind(t *testing.T, kind, path string) {
	t.Helper()
	switch kind {
	case "file":
		must(t, os.WriteFile(path, []byte("a\n"), 0o644))
	case "link":
		plantLink(t, "other.txt", path)
	case "folder":
		must(t, os.Mkdir(path, 0o755))
		must(t, os.WriteFile(filepath.Join(path, "in.txt"), []byte("in\n"), 0o644))
	default:
		t.Fatalf("no kind %q", kind)
	}
}

// whatItIs is what the entry at path is itself, with no link followed, or "" where none is there.
func whatItIs(path string) string {
	info, err := os.Lstat(path)
	if err != nil {
		return ""
	}
	if info.Mode()&fs.ModeSymlink != 0 {
		target, err := os.Readlink(path)
		return fmt.Sprintf("a link to %s, %v", target, err)
	}
	if info.IsDir() {
		names, err := os.ReadDir(path)
		return fmt.Sprintf("a folder holding %v, %v", names, err)
	}
	b, err := os.ReadFile(path)
	return fmt.Sprintf("a file holding %q, %v", b, err)
}

// ownName is whether a and b are two names of one entry, with no link followed.
func ownName(a, b string) bool {
	at, err := os.Lstat(a)
	if err != nil {
		return false
	}
	bt, err := os.Lstat(b)
	return err == nil && os.SameFile(at, bt)
}

// caseAlone asks move, the system's own call with no look before it, for a to A in dir, for a file,
// a link and a folder. The answer is nil or fs.ErrExist, by the folder and the system. Either way
// one entry has that name, in one case or the other, it is what it was, and no other changes.
func caseAlone(t *testing.T, move func(dir string) error) {
	t.Helper()
	tried := 0
	for _, kind := range []string{"file", "link", "folder"} {
		dir := t.TempDir()
		must(t, os.WriteFile(filepath.Join(dir, "other.txt"), []byte("other\n"), 0o644))
		plantKind(t, kind, filepath.Join(dir, "a"))
		was := whatItIs(filepath.Join(dir, "a"))
		err := move(dir)
		if err != nil && !errors.Is(err, fs.ErrExist) {
			t.Errorf("a %s from a to A: %v, want nil or fs.ErrExist", kind, err)
		}
		list, lerr := os.ReadDir(dir)
		must(t, lerr)
		var names []string
		for _, e := range list {
			if strings.EqualFold(e.Name(), "a") {
				names = append(names, e.Name())
			}
		}
		t.Logf("a %s from a to A answered %v and left %q", kind, err, names)
		if len(names) != 1 || len(list) != 2 {
			t.Errorf("a %s from a to A answered %v and left %v, want it under one name, beside other.txt", kind, err, list)
			continue
		}
		if is := whatItIs(filepath.Join(dir, names[0])); is != was {
			t.Errorf("a %s from a to A answered %v and is now %s, was %s", kind, err, is, was)
		}
		holds(t, dir, "other.txt", "other\n")
		tried++
	}
	if tried != 3 {
		t.Errorf("held %d of 3 kinds", tried)
	}
}
