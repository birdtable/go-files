package scratch_test

import (
	"fmt"
	"log"
	"os"

	"github.com/birdtable/go-files/scratch"
)

// The README shows this function as it is, and a test holds the two the same.
//
//nolint:forbidigo // cli.errors.3: an Example's output is its stdout, which go test compares with the Output line
func ExampleMake() {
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

	// First take away what stopped runs left. A folder a run still holds stays.
	left, err := scratch.Sweep(root, "run-", scratch.Options{})
	if err != nil {
		log.Fatal(err)
	}
	for _, l := range left {
		if l.Err != nil {
			log.Print(l.Err)
		}
	}

	f, err := scratch.Make(root, "run-")
	if err != nil {
		log.Fatal(err)
	}
	if err := root.WriteFile(f.Name()+"/out.txt", []byte("hello\n"), 0o600); err != nil {
		log.Fatal(err)
	}

	// Another run's sweep would leave it, here one that only looks.
	now, err := scratch.Sweep(root, "run-", scratch.Options{Dry: true})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(len(now), now[0].Held)

	if err := f.Remove(); err != nil {
		log.Fatal(err)
	}
	now, err = scratch.Sweep(root, "run-", scratch.Options{Dry: true})
	fmt.Println(len(now), err)
	// Output:
	// 1 true
	// 0 <nil>
}
