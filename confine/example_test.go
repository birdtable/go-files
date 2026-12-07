package confine_test

import (
	"errors"
	"fmt"
	"log"
	"os"

	"github.com/birdtable/go-files/confine"
)

// A program saves files whose names a user gives, inside its own folder and nowhere else. A name
// through a link someone put in the folder is rejected, even a link that leads back inside. The
// README shows this function as it is, and a test holds the two the same.
//
//nolint:forbidigo // cli.errors.3: an Example's output is its stdout, which go test compares with the Output line
func ExampleOpen() {
	dir, err := os.MkdirTemp("", "myprogram")
	if err != nil {
		log.Fatal(err)
	}
	defer os.RemoveAll(dir)
	root, err := os.OpenRoot(dir)
	if err == nil {
		err = confine.LinkFolder(root, dir, "uploads")
	}
	if err != nil {
		log.Fatal(err)
	}
	defer root.Close()
	f, err := confine.Open(root, "notes.txt", os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		log.Fatal(err)
	}
	f.Close()
	// uploads leads back to dir itself, and Open still rejects the name.
	_, err = confine.Open(root, "uploads/notes.txt", os.O_RDWR|os.O_CREATE, 0o600)
	fmt.Println(errors.Is(err, confine.ErrOutside))
	// Output: true
}
