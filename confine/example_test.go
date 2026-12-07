package confine_test

import (
	"errors"
	"fmt"
	"log"
	"os"

	"github.com/birdtable/go-files/confine"
)

// A program saves files whose names a user gives, inside its own folder and nowhere else. A name
// that climbs out is rejected, and so is one through a link someone put in the folder, even a link
// that leads back inside.
func ExampleOpen() {
	dir, err := os.MkdirTemp("", "myprogram")
	if err != nil {
		log.Fatal(err)
	}
	defer os.RemoveAll(dir)
	root, err := os.OpenRoot(dir)
	if err != nil {
		log.Fatal(err)
	}
	defer root.Close()
	if err := confine.LinkFolder(root, dir, "uploads"); err != nil {
		log.Fatal(err)
	}

	for _, input := range []string{"notes.txt", "../notes.txt", "uploads/notes.txt"} {
		name, err := confine.Local(input)
		if err == nil {
			var f *os.File
			if f, err = confine.Open(root, name, os.O_RDWR|os.O_CREATE, 0o600); err == nil {
				err = f.Close()
			}
		}
		switch {
		case errors.Is(err, confine.ErrOutside):
			fmt.Println(input, "rejected")
		case err != nil:
			log.Fatal(err)
		default:
			fmt.Println(input, "saved")
		}
	}
	// Output:
	// notes.txt saved
	// ../notes.txt rejected
	// uploads/notes.txt rejected
}
