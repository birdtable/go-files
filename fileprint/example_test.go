package fileprint_test

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"time"

	"github.com/birdtable/go-files/fileprint"
)

// A program reads its settings file once, and again only once the file moves.
//
//nolint:forbidigo // cli.errors.3: an Example's output is its stdout, which go test compares with the Output line
func ExampleKept() {
	dir, err := os.MkdirTemp("", "fileprint")
	if err != nil {
		log.Fatal(err)
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, "settings")
	// save writes the file with its time an hour back, so a print of it is settled.
	save := func(body string) {
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			log.Fatal(err)
		}
		hour := time.Now().Add(-time.Hour)
		if err := os.Chtimes(path, hour, hour); err != nil {
			log.Fatal(err)
		}
	}
	read := func(began time.Time) (string, fileprint.Print, error) {
		body, err := os.ReadFile(path)
		return string(body), fileprint.Take(began, path), err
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
	hits, misses := settings.Counts()
	fmt.Println(hits, "kept,", misses, "read")
	// Output:
	// colour=blue
	// colour=blue
	// colour=green
	// 1 kept, 2 read
}
