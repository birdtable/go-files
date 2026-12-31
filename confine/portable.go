package confine

import "github.com/birdtable/go-files/portable"

// Portable answers whether name, one name in a folder, means one file, and the same one, on every
// system this module builds for, by the strictest of their rules on every host, and its key: the
// form two names share when a folder that folds case reads them as one. It looks at nothing on
// disk. A path is checked a name at a time; "/" is refused in a name.
//
// It is portable.Name, the same key and the same error, matching fs.ErrInvalid: that call's comment
// has every name it refuses, what the key is, and what is left open. A program that wants this rule
// alone, or is built for WebAssembly, calls portable.Name.
func Portable(name string) (key string, err error) {
	return portable.Name(name) //nolint:wrapcheck // go.errors.2: this is that call, its error's text with it, as a caller of either reads the same refusal
}
