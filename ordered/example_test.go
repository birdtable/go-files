package ordered_test

import (
	"errors"
	"fmt"
	"log"

	"github.com/birdtable/go-files/ordered"
)

// A program reads a document someone else wrote: the keys keep their order and their lines, yes is
// YAML 1.1's true, and a key written twice is refused by its line. The README shows this function as
// it is, and a test holds the two the same.
//
//nolint:forbidigo // cli.errors.3: an Example's output is its stdout, which go test compares with the Output line
func ExampleParseStrict() {
	v, err := ordered.ParseStrict([]byte("name: till\nopen: yes\nports: [80, 443]\n"))
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(ordered.JSON(v, -1))
	fmt.Println("ports is on line", ordered.LineAt(v, []string{"ports"}))

	_, err = ordered.ParseStrict([]byte("name: till\nname: kiosk\n"))
	if refused, ok := errors.AsType[*ordered.SyntaxError](err); ok {
		fmt.Println(refused.Detail)
	}
	// Output:
	// {"name": "till", "open": true, "ports": [80, 443]}
	// ports is on line 3
	// line 2: the key name is written again, first at line 1
}
