package canon_test

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"log"

	"github.com/birdtable/go-files/canon"
)

// A program reads a document someone else wrote, spaces and all, and hashes its canonical bytes, so
// the same document written another way has the same hash.
//
//nolint:forbidigo // cli.errors.3: an Example's output is its stdout, which go test compares with the Output line
func ExampleEncode() {
	for _, doc := range []string{`{"name": "ada", "age": 36.0}`, `{"age":36,"name":"\u0061da"}`} {
		v, err := canon.Decode([]byte(doc))
		if err != nil {
			log.Fatal(err)
		}
		b, err := canon.Encode(v, canon.Canonical)
		if err != nil {
			log.Fatal(err)
		}
		fmt.Printf("%s %x\n", b, sha256.Sum256(b))
	}
	// Output:
	// {"age":36,"name":"ada"} 23fb878103e344565d49cc647c07138b5dde8d203db5e77cd1dfb6473af9a74d
	// {"age":36,"name":"ada"} 23fb878103e344565d49cc647c07138b5dde8d203db5e77cd1dfb6473af9a74d
}

// A document that names one key twice is refused: one reader takes the first value and another the
// last. The refusal says its kind and the byte it stands at.
//
//nolint:forbidigo // cli.errors.3: an Example's output is its stdout, which go test compares with the Output line
func ExampleDecode() {
	_, err := canon.Decode([]byte(`{"admin":false,"admin":true}`))
	var refused *canon.Error
	if errors.As(err, &refused) && refused.Kind == canon.DuplicateKey {
		fmt.Println(refused.Offset, err)
	}
	// Output: 15 canon: duplicate key at byte 15: "admin" twice
}
