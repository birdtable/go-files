package filestest

import (
	"errors"
	"fmt"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/birdtable/go-files/confine"
)

// Files is every file below dir, by its slash path from dir, with its bytes, so a test compares a
// folder before and after with maps.Equal. skip names folders, each by its own name and not a path,
// that are not entered at any depth below dir; dir itself always is, and a file of such a name is
// read. dir may be reached through a link.
//
// It fails the test, saying dir, where it finds no file, so no compare passes on nothing, and where
// skip left none; and saying the name too at a link, a junction, a pipe, a socket or a device, which
// is not opened, and at a file or a folder that cannot be read.
func Files(t testing.TB, dir string, skip ...string) map[string]string {
	t.Helper()
	files, err := filesBelow(dir, skip)
	if err != nil {
		t.Fatalf("filestest.Files %s: %v", dir, err)
	}
	return files
}

// filesBelow is Files, answering its error.
func filesBelow(dir string, skip []string) (files map[string]string, err error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, fmt.Errorf("opened as a folder: %w", err)
	}
	defer func() { err = errors.Join(err, root.Close()) }()
	files = map[string]string{}
	err = fs.WalkDir(root.FS(), ".", func(p string, d fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return fmt.Errorf("%s: %w", p, err)
		case d.IsDir() && slices.Contains(skip, d.Name()): // dir's own name here is "."
			return fs.SkipDir
		case d.IsDir():
			return nil
		case !d.Type().IsRegular():
			return fmt.Errorf("%s is a link, a pipe or a device (%v), and is not opened", p, d.Type())
		}
		b, err := confine.ReadCapped(root, filepath.FromSlash(p), math.MaxInt64)
		if err != nil {
			return fmt.Errorf("%s: %w", p, err) // p, as err's own name has the system's separators
		}
		files[p] = string(b)
		return nil
	})
	if err == nil && len(files) == 0 {
		err = fmt.Errorf("no file below it, with the folders %q skipped", skip)
	}
	return files, err
}
