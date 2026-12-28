package appdirs_test

import (
	"fmt"
	"log"
	"os"
	"path/filepath"

	"github.com/birdtable/go-files/appdirs"
	"github.com/birdtable/go-files/confine"
)

// cacheIn makes the folder cache beneath the program app's own temp folder and answers it as a
// root: the temp folder opened as a root, and the sub-folder made beneath it by confine.Mkdir,
// which follows no link, refuses a folder swapped on the way and answers the folder it made, so
// there is no join-then-mkdir race. appdirs has no call of its own for this, and
// appdirs/README.md shows this function as it is.
func cacheIn(app string) (*os.Root, error) {
	dir, err := appdirs.Temp(app)
	if err != nil {
		return nil, err
	}
	top, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	defer top.Close()
	return confine.Mkdir(top, "cache", 0o700) // on Windows the owner-only list, as Temp's
}

// A program keeps a cache beneath its own temp folder, made by handle. appdirs/README.md shows
// cacheIn as it is.
func ExampleTemp_sub() {
	cache, err := cacheIn("go-files-example")
	if err != nil {
		log.Fatal(err)
	}
	defer cache.Close()
	if err := cache.WriteFile("index", []byte("v1"), 0o600); err != nil {
		log.Fatal(err)
	}
	b, err := cache.ReadFile("index")
	fmt.Println(string(b), err)
	// Output: v1 <nil>
}

// A program binds its sockets in run folders below one short folder. appdirs/README.md shows this
// function as it is.
//
//nolint:forbidigo // cli.errors.3: an Example's output is its stdout, which go test compares with the Output line
func ExampleShortTemp() {
	dir, err := appdirs.ShortTemp("go-files-example", len("run-0123456789/s.sock"))
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(filepath.IsAbs(dir))
	// Output: true
}

// A path is asked by its text alone, so the file need not be there. appdirs/README.md shows this
// function as it is.
//
//nolint:forbidigo // cli.errors.3: an Example's output is its stdout, which go test compares with the Output line
func ExampleTempRoots() {
	roots := appdirs.TempRoots()
	fmt.Println(roots.Holds(filepath.Join(os.TempDir(), "x")))
	fmt.Println(roots.Holds("x")) // a relative path is below no folder
	// Output:
	// true
	// false
}

// A program reads a file that another keeps at a fixed path on each system. appdirs/README.md shows
// this function as it is.
//
//nolint:forbidigo // cli.errors.3: an Example's output is its stdout, which go test compares with the Output line
func ExamplePerSystem_Here() {
	settings := appdirs.PerSystem{
		Darwin:  "/Library/Application Support/Example/settings.json",
		Linux:   "/etc/example/settings.json",
		Windows: `C:\Program Files\Example\settings.json`,
	}
	path, ok := settings.Here()
	if !ok {
		fmt.Println("Example keeps no settings on this system")
		return
	}
	fmt.Println(filepath.Base(path))
	// Output: settings.json
}
