package sockettest

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// No Go file of the module but this package's measures sun_path, and appdirs/temp_unix.go, whose
// ShortTemp answers a caller by that limit and may not import a package of the tests: a socket test
// takes its folder from Dir.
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
	const shipped = "../../appdirs/temp_unix.go" // ShortTemp's limit, the one use outside a test
	var found []string
	measured := false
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
			if p := filepath.ToSlash(path); p == shipped {
				measured = true
			} else {
				found = append(found, p)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if !measured {
		t.Errorf("%s measures no sun_path, so its exemption here is to go", shipped)
	}
	if len(found) > 0 {
		t.Errorf("%s measure sun_path, and want each to take its folder from sockettest.Dir", strings.Join(found, ", "))
	}
}
