package canon_test

import (
	"encoding/json"
	"encoding/json/jsontext"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/go-files/canon"
)

// FuzzDecode holds Decode, the reader of JSON the program did not write, to
// its contract on any input: it never panics, it refuses with one of its
// kinds at an offset inside the input, it refuses whatever the standard
// library's validator refuses, and a value it reads encodes in every layout
// to bytes that read back as the same value and encode again to the same
// bytes. Its Canonical bytes are what jsontext, the standard library's RFC
// 8785, makes of the input, so canon reads JSON as the RFC does. More seeds
// are in testdata/fuzz/FuzzDecode. It runs in CI's daily tier; go test runs
// the seeds.
func FuzzDecode(f *testing.F) {
	for _, seed := range []string{
		`{"b":[1,2.5,-0,1e400],"a":{"":null}}`,
		u(`"U+d83dU+de00U+00e9U+00E9"`),
		u(`{"a":1,"U+0061":2}`),
		"[9007199254740991,9007199254740992]",
		"[1e-400,0e-400,5e-324]",
		"[0e100000,1e0000002,1e-100000]",
		nearOne + zeros(746) + "e-799",
		nearOne + zeros(747) + "e-800",
		"\xef\xbb\xbf[]",
		`"\ud800A"`,
		strings.Repeat("[", 600),
	} {
		f.Add([]byte(seed))
	}
	decodeKinds := []canon.Kind{canon.BadSyntax, canon.BadUTF8, canon.DuplicateKey, canon.TooLarge, canon.Underflow, canon.TooDeep}
	f.Fuzz(func(t *testing.T, b []byte) {
		v, err := canon.Decode(b)
		if err != nil {
			var ce *canon.Error
			if !errors.As(err, &ce) || !slices.Contains(decodeKinds, ce.Kind) {
				t.Fatalf("Decode refused with %v, not one of its kinds", err)
			}
			if ce.Offset < 0 || ce.Offset > len(b) {
				t.Fatalf("offset %d is outside the input of %d bytes", ce.Offset, len(b))
			}
			if json.Valid(b) && ce.Kind == canon.BadSyntax {
				t.Fatalf("Decode calls valid JSON bad syntax: %v", err)
			}
			return
		}
		if !json.Valid(b) {
			t.Fatalf("Decode read %q, which is not JSON", b)
		}
		canonical, err := canon.Encode(v, canon.Canonical)
		if err != nil {
			t.Fatalf("Encode refused a decoded value: %v", err)
		}
		jcs := jsontext.Value(slices.Clone(b))
		if err := jcs.Canonicalize(); err != nil || string(jcs) != string(canonical) {
			t.Fatalf("jsontext canonicalizes %q to %q, %v; canon wrote %q", b, jcs, err, canonical)
		}
		for _, layout := range layouts() {
			enc, err := canon.Encode(v, layout)
			if err != nil {
				t.Fatalf("Encode refused a decoded value: %v", err)
			}
			back, err := canon.Decode(enc)
			if err != nil {
				t.Fatalf("Decode refused canon's own bytes %q: %v", enc, err)
			}
			if !reflect.DeepEqual(back, v) {
				t.Fatalf("the encoding of a decoded value read back as another value")
			}
			again, err := canon.Encode(back, layout)
			if err != nil || string(again) != string(enc) {
				t.Fatalf("encoding twice gave other bytes")
			}
		}
	})
}

// FuzzRoundTrip draws values from the fuzzer's bytes and holds every one to
// the round-trip properties of roundTrip.
func FuzzRoundTrip(f *testing.F) {
	for _, seed := range []string{"", "\x07\x03\x07\x02", "\x06\x04\x06\x04\x06\x04\x06\x04\x06\x04\x06\x04\x06\x04\x03", "\x07\x04\x05\x13\x14\x15\x16\x17\x05"} {
		f.Add([]byte(seed))
	}
	f.Fuzz(func(t *testing.T, b []byte) {
		roundTrip(t, gen(&entropy{b: b}, 0))
	})
}
