package jsonl_test

import (
	"bytes"
	"encoding/json/jsontext"
	"errors"
	"io"
	"testing"

	"github.com/birdtable/go-files/jsonl"
)

// FuzzReader reads any bytes, with Canonical and without. Every error is io.EOF or a *LineError
// naming a line of the input, and is answered again by the next Next. Every record read is
// written by Marshal as one line, which a canonical read takes and Marshal writes again byte for
// byte; under Canonical that line is the input's own. Only a record read without Canonical may
// be refused by Marshal, and only with ErrInexactInteger or ErrNumber. It runs in CI's daily tier;
// go test runs its seeds.
func FuzzReader(f *testing.F) {
	for _, seed := range []string{
		"",
		"\n",
		`{}` + "\n",
		`{"a":1}` + "\n" + `{"b":[1,{"d":2,"c":3}]}`,
		`{"b":1,"a":{"z":[],"y":{}}}` + "\n",
		`{"a":1,"a":2}` + "\n",
		`{"a":{"b":1,"b":2}}` + "\n",
		`{"a":1}` + "\r\n",
		" \t\n",
		`{"a":1,}` + "\n",
		`[1]` + "\n",
		"{\"a\":\"\\u0041\\/\"}\n",
		`{"id":9223372036854775807,"f":1.0e-2}` + "\n",
		`{"a":[1e400,"1e400"]}` + "\n",
		`{"a":{"b":1e-400}}` + "\n",
		`{"a":0e100000,"b":1e100000}` + "\n",
		"{\"\U0001F600\":1,\"\":2}\n",
		"{\"a\":\"\xff\"}\n",
	} {
		f.Add([]byte(seed), false)
		f.Add([]byte(seed), true)
	}
	f.Fuzz(func(t *testing.T, in []byte, canonical bool) {
		opts := []jsonl.ReadOption{jsonl.MaxLine(1 << 16)}
		if canonical {
			opts = append(opts, jsonl.Canonical())
		}
		lines := bytes.SplitAfter(in, []byte("\n"))
		r := jsonl.NewReader(bytes.NewReader(in), opts...)
		for {
			var v jsontext.Value
			err := r.Next(&v)
			if errors.Is(err, io.EOF) {
				return
			}
			if err != nil {
				var le *jsonl.LineError
				if !errors.As(err, &le) || le.Line < 1 || le.Line > len(lines) {
					t.Fatalf("Next = %v, want a *LineError naming one of the %d lines", err, len(lines))
				}
				if again := r.Next(&v); again != err { //nolint:errorlint // the error is answered again as the same value
					t.Fatalf("Next after %v = %v, want the error again", err, again)
				}
				return
			}
			line, err := jsonl.Marshal(v)
			if !canonical && (errors.Is(err, jsonl.ErrInexactInteger) || errors.Is(err, jsonl.ErrNumber)) {
				continue
			}
			if err != nil {
				t.Fatalf("Marshal of the record of line %d, %q = %v", r.Line(), v, err)
			}
			if bytes.IndexByte(line, '\n') != len(line)-1 {
				t.Fatalf("Marshal = %q, want one line ended by its one newline", line)
			}
			if canonical && !bytes.Equal(line, lines[r.Line()-1]) {
				t.Fatalf("Marshal of line %d read under Canonical = %q, want the line, %q", r.Line(), line, lines[r.Line()-1])
			}
			var back jsontext.Value
			if err := jsonl.NewReader(bytes.NewReader(line), jsonl.Canonical()).Next(&back); err != nil {
				t.Fatalf("a canonical read of Marshal's %q = %v", line, err)
			}
			again, err := jsonl.Marshal(back)
			if err != nil || !bytes.Equal(again, line) {
				t.Fatalf("Marshal of %q read back = %q, %v; want the same bytes", line, again, err)
			}
		}
	})
}
