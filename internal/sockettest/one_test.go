package sockettest

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// No Go file of the module but this package's measures sun_path: a socket test takes its folder
// from Dir.
//
// What it costs when this fails: two packages' socket tests each keep a copy of the folder's
// rule, and a fix made to one (a long TMPDIR, /tmp resolved only when needed) leaves the other
// red, or silently binding outside the run's temp folder.
func TestOnlyThisPackageMeasuresSunPath(t *testing.T) {
	t.Parallel()
	root := filepath.Join("..", "..")
	here, err := filepath.Abs(".")
	if err != nil {
		t.Fatal(err)
	}
	var found []string
	err = filepath.WalkDir(root, func(path string, e fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return err
		case e.IsDir() && path != root && (strings.HasPrefix(e.Name(), ".") || e.Name() == "build"):
			return filepath.SkipDir
		case e.IsDir() || !strings.HasSuffix(path, ".go"):
			return nil
		}
		if abs, err := filepath.Abs(filepath.Dir(path)); err != nil || abs == here {
			return err
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if bytes.Contains(b, []byte("RawSockaddrUnix{}.Path")) {
			found = append(found, filepath.ToSlash(path))
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(found) > 0 {
		t.Errorf("%s measure sun_path, and want each to take its folder from sockettest.Dir", strings.Join(found, ", "))
	}
}
