// Package copyhook carries confine's copy of a tree that flushes nothing, folder or file, to
// filestest.CopyTree, whose fixture a power cut may lose, as the test that copied it is lost too.
// confine sets it once, from a package-level var, as it is loaded, so no exported name of confine
// carries it, and no package outside this module can import this one to set or read it. A second
// Set is a programmer error, and panics; a CopyTree before any Set is refused, never answered by
// the copy that flushes, so a broken wire shows as an error and not as a slow test.
// It imports the standard library alone.
package copyhook

import (
	"errors"
	"os"

	_ "github.com/birdtable/go-testkit"
)

// unflushed is the copy Set took, nil before it.
//
//nolint:gochecknoglobals // the ruling on go-files#130:the one copy confine sets as it is loaded, which no init may register and no exported name of confine may carry
var unflushed func(dst, src *os.Root) error

// Set takes copyTree as the copy that flushes nothing, and answers true, for the package-level var
// of confine that calls it. A second Set, or a nil copyTree, panics: confine's var is its one caller.
func Set(copyTree func(dst, src *os.Root) error) bool {
	if copyTree == nil {
		panic("copyhook.Set: the copy that flushes nothing is set once, by confine, to a copy") //nolint:forbidigo // go.errors.3: a programmer error, as confine's var is the one caller
	}
	unflushed = copyTree
	return true
}

// CopyTree copies src into dst as the copy Set took does, flushing nothing, and refuses the copy
// where none is set.
func CopyTree(dst, src *os.Root) error {
	if unflushed == nil {
		return errors.New("copyhook.CopyTree: no copy that flushes nothing is set: confine sets it as it is loaded")
	}
	return unflushed(dst, src)
}
