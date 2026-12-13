package jsonl_test

import (
	"bytes"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"log"
	"strings"

	"github.com/birdtable/go-files/jsonl"
)

// A program keeps its records one a line. It writes two, in its struct's field order, and reads
// them back, refusing a field it does not know and a line another write would change.
//
//nolint:forbidigo // cli.errors.3: an Example's output is its stdout, which go test compares with the Output line
func ExampleReader() {
	type note struct {
		Title string `json:"title"`
		ID    int64  `json:"id"`
	}
	var file bytes.Buffer
	w := jsonl.NewWriter(&file)
	for _, n := range []note{{"first", 1}, {"second", 2}} {
		if err := w.Write(n); err != nil {
			log.Fatal(err)
		}
	}
	fmt.Print(file.String())

	r := jsonl.NewReader(&file, jsonl.Canonical(), jsonl.Decode(json.RejectUnknownMembers(true)))
	for {
		var n note
		err := r.Next(&n)
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			log.Fatal(err)
		}
		fmt.Println(r.Line(), n.Title)
	}
	// Output:
	// {"id":1,"title":"first"}
	// {"id":2,"title":"second"}
	// 1 first
	// 2 second
}

// A file with a name twice in one record is refused at that record's line, never read as the
// last of the two.
//
//nolint:forbidigo // cli.errors.3: an Example's output is its stdout, which go test compares with the Output line
func ExampleLineError() {
	r := jsonl.NewReader(strings.NewReader(`{"id":1}` + "\n" + `{"id":2,"id":3}` + "\n"))
	for {
		var rec map[string]int
		err := r.Next(&rec)
		if errors.Is(err, io.EOF) {
			break
		}
		if le, ok := errors.AsType[*jsonl.LineError](err); ok {
			fmt.Println(le.Line, errors.Is(err, jsonl.ErrDuplicateName))
			break
		}
	}
	// Output: 2 true
}
