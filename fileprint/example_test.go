package fileprint_test

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"time"

	"github.com/birdtable/go-files/fileprint"
)

// A program reads its settings file, and again once the file moves. A file changed within Settle
// of the read, as this one just was, is read again at each Get until it settles.
//
//nolint:forbidigo // cli.errors.3: an Example's output is its stdout, which go test compares with the Output line
func ExampleKept() {
	dir, err := os.MkdirTemp("", "fileprint")
	if err != nil {
		log.Fatal(err)
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, "settings")
	// save writes the file with its modification time an hour back.
	save := func(body string) {
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			log.Fatal(err)
		}
		hour := time.Now().Add(-time.Hour)
		if err := os.Chtimes(path, hour, hour); err != nil {
			log.Fatal(err)
		}
	}
	read := func() (string, fileprint.Print, error) {
		look := fileprint.Begin(path)
		body, err := os.ReadFile(path)
		return string(body), look.Take(), err
	}

	var settings fileprint.Kept[string, string]
	save("colour=blue")
	for _, body := range []string{"", "", "colour=green"} {
		if body != "" {
			save(body)
		}
		got, err := settings.Get(path, read)
		if err != nil {
			log.Fatal(err)
		}
		fmt.Println(got)
	}
	// Output:
	// colour=blue
	// colour=blue
	// colour=green
}
