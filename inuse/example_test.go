package inuse_test

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"

	"github.com/birdtable/go-files/inuse"
)

// remove removes the file at path, a full path, and says who uses it where the system will not.
// It asks once, after its own try has failed, and quotes each name, which is another program's
// text. inuse/README.md shows this function as it is.
//
//nolint:wrapcheck // go.errors.2: os.Remove's error is answered as it is, as it names the path
func remove(path string) error {
	err := os.Remove(path)
	if err == nil || errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	programs, askErr := inuse.By(path)
	if askErr != nil || len(programs) == 0 {
		return err // nobody the system lists, or it cannot be asked: the first error says all there is
	}
	var using []string
	for _, p := range programs {
		using = append(using, fmt.Sprintf("%q (process %d)", p.Name, p.PID))
	}
	return fmt.Errorf("%w; close %s and try again", err, strings.Join(using, ", "))
}

// A program removes a file, and names who holds it where that fails. Here nobody does.
//
//nolint:forbidigo // cli.errors.3: an Example's output is its stdout, which go test compares with the Output line
func ExampleBy() {
	f, err := os.CreateTemp("", "kiln")
	if err != nil {
		fmt.Println(err)
		return
	}
	if err := f.Close(); err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(remove(f.Name()))
	// Output: <nil>
}
