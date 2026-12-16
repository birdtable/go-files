package keep

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"io/fs"
	"path/filepath"
	"testing"
)

// What it costs when this fails: a relative or unclean folder is taken, and the store lands in
// whatever folder the process stands in, or one a ".." leads to.
func TestOpenRefusesARelativeOrUncleanPath(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	sep := string(filepath.Separator)
	for _, folder := range []string{"", "keep", dir + sep + "a" + sep + ".." + sep + "b", dir + sep} {
		if s, err := Open(folder); !errors.Is(err, fs.ErrInvalid) {
			t.Errorf("Open(%q) is %v, %v, and want fs.ErrInvalid", folder, s, err)
		}
	}
}

// sealed is body with its SHA-256 after it, as encodeEntry ends an entry.
func sealed(body []byte) []byte {
	sum := sha256.Sum256(body)
	return append(append([]byte(nil), body...), sum[:]...)
}

// What it costs when this fails: an entry's bytes read back as another key, print or value than
// were written, or bytes no Put wrote, an entry cut short among them, parse as an entry.
func TestAnEntryReadsBackAsWrittenAndNothingElseParses(t *testing.T) {
	t.Parallel()
	b := encodeEntry("the key", []byte("the print"), []byte("the value"))
	k, p, v, ok := decodeEntry(b)
	if !ok || k != "the key" || string(p) != "the print" || string(v) != "the value" {
		t.Fatalf("an entry reads back as %q %q %q %v", k, p, v, ok)
	}
	body := b[:len(b)-sha256.Size]
	at := len(entryMagic)
	flipped := append([]byte(nil), b...)
	flipped[len(body)-1] ^= 1
	for _, c := range []struct {
		what string
		b    []byte
	}{
		{"no bytes", nil},
		{"cut short", b[:len(b)-1]},
		{"cut short with its sum made again", sealed(body[:len(body)-1])},
		{"a byte of the value changed", flipped},
		{"another head", sealed(append([]byte("go-files keeP\x00"), body[at:]...))},
		{"another version", sealed(append(append(append([]byte(nil), entryMagic...), entryVersion+1), body[at+1:]...))},
		{"a key's length written long", sealed(append(append(append([]byte(nil), body[:at+1]...), 0x87, 0x00), body[at+2:]...))},
		{"a byte past the value", sealed(append(append([]byte(nil), body...), 0))},
	} {
		if _, _, _, ok := decodeEntry(c.b); ok {
			t.Errorf("%s parses as an entry", c.what)
		}
	}
}

// FuzzDecodeEntry holds that decodeEntry never panics, and that bytes it reads are the bytes
// encodeEntry writes of what it read: one entry has one layout.
func FuzzDecodeEntry(f *testing.F) {
	f.Add(encodeEntry("k", []byte("p"), []byte("v")))
	f.Add(encodeEntry("", nil, nil))
	f.Add(sealed(append(append([]byte(nil), entryMagic...), entryVersion, 0, 0, 0)))
	f.Fuzz(func(t *testing.T, b []byte) {
		k, p, v, ok := decodeEntry(b)
		if !ok {
			return
		}
		if again := encodeEntry(k, p, v); !bytes.Equal(again, b) {
			t.Fatalf("decodeEntry read %x, and encodeEntry writes it back as %x", b, again)
		}
	})
}
