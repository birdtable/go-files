package ordered_test

import (
	"testing"

	"github.com/birdtable/go-files/ordered"
)

// TestAPointerMadeOfKeysReadsBackToThem: a key with / or ~ in it comes back the same through
// Pointer.
//
// What it costs when this fails: a key with / or ~ in it is read as two keys, or as another one.
func TestAPointerMadeOfKeysReadsBackToThem(t *testing.T) {
	t.Parallel()
	doc, err := ordered.ParseStrict([]byte(`{"a/b": {"c~d": {"~1/": "found"}}}`))
	if err != nil {
		t.Fatal(err)
	}
	at := ordered.PointerOf("a/b", "c~d", "~1/")
	if got, ok := ordered.Pointer(doc, at); !ok || got != "found" {
		t.Errorf("%q: %v, %v", at, got, ok)
	}
	if got := ordered.PointerOf(); got != "" {
		t.Errorf("no key: %q, want the whole document", got)
	}
}

// What it costs when this fails: a pointer into a document answers another value than the one it names,
// or names one value in two ways.
func TestPointerFindsWhatRFC6901PointsAt(t *testing.T) {
	t.Parallel()
	doc, err := ordered.ParseStrict([]byte("a:\n  - x\n  - {b: y}\n'': z\n"))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		at    string
		want  any
		found bool
	}{
		{"/a/0", "x", true},
		{"/a/1/b", "y", true},
		{"/", "z", true},
		{"a", nil, false},
		{"/b", nil, false},
		{"/a/2", nil, false},
		{"/a/-1", nil, false},
		{"/a/01", nil, false},
		{"/a/+1", nil, false},
		{"/a/-", nil, false},
		{"/a/0/x", nil, false},
	} {
		if got, ok := ordered.Pointer(doc, tc.at); ok != tc.found || got != tc.want {
			t.Errorf("%q: %v, %v; want %v, %v", tc.at, got, ok, tc.want, tc.found)
		}
	}
	if whole, ok := ordered.Pointer(doc, ""); !ok || whole != doc {
		t.Errorf("the empty pointer: %v, %v; want the whole document", whole, ok)
	}
}
