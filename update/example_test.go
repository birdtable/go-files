package update_test

import (
	"context"
	"fmt"
	"log"
	"os"
	"path/filepath"

	"github.com/birdtable/go-files/update"
)

// A program counts its runs in a file of its own folder. Each run adds one under the lock, so two
// runs at once never count as one; the first run finds no file and starts from zero.
func ExampleJSON() {
	dir, err := os.MkdirTemp("", "myprogram")
	if err != nil {
		log.Fatal(err)
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, "runs.json")

	type runs struct {
		Count int `json:"count"`
	}
	for range 2 {
		if _, err := update.JSON(context.Background(), path, func(r *runs) (bool, error) {
			r.Count++
			return true, nil
		}); err != nil {
			log.Fatal(err)
		}
	}

	b, err := os.ReadFile(path)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Print(string(b))
	// Output:
	// {
	//   "count": 2
	// }
}
