//go:build unix

package fileprint

import (
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

// What it costs when this fails: a print read back from disk holds other stats than Take found,
// and it either stands for files that moved or moves for files that did not.
func TestAPrintReadBackHoldsEachPathAsTakeFoundIt(t *testing.T) {
	t.Parallel()
	old := time.Now().Add(-time.Hour).Truncate(time.Second).Add(123456789)
	f := &files{by: map[string]info{
		"there": {size: 42, mod: old, mode: 0o640, id: sysID{dev: 1 << 40, ino: 7, change: old.Add(time.Minute)}},
	}}
	p := f.take(time.Now(), "there", "absent")
	if !p.Settled() {
		t.Fatal("a print of an hour-old file and a path not there is not settled")
	}
	b, err := p.MarshalBinary()
	if err != nil {
		t.Fatalf("MarshalBinary: %v", err)
	}
	back, err := DecodePrint(b)
	if err != nil {
		t.Fatalf("DecodePrint of what MarshalBinary wrote: %v", err)
	}
	if !back.Settled() || !slices.Equal(back.Paths(), p.Paths()) {
		t.Fatalf("read back: Settled %v and paths %q, and want true and %q", back.Settled(), back.Paths(), p.Paths())
	}
	for i := range p.seen {
		if !back.seen[i].same(p.seen[i]) {
			t.Errorf("read back, %q is %+v, and Take found %+v", p.seen[i].path, back.seen[i], p.seen[i])
		}
	}

	gone := filepath.Join(t.TempDir(), "made later")
	onDisk, err := Begin(gone).Take().MarshalBinary()
	if err != nil {
		t.Fatalf("MarshalBinary of a print on disk: %v", err)
	}
	read, err := DecodePrint(onDisk)
	if err != nil {
		t.Fatalf("DecodePrint of a print on disk: %v", err)
	}
	if path, moved := read.Moved(); moved {
		t.Fatalf("a print of a path not there, read back, has moved at %q with nothing made", path)
	}
	if err := os.WriteFile(gone, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if path, moved := read.Moved(); !moved || path != gone {
		t.Errorf("a print read back has Moved %q %v once a file is made at its path, and want %q true", path, moved, gone)
	}
}

// What it costs when this fails: bytes that hold a field no stat gives, or a field written in more
// than one way, are read as a print, and one print reads back from many encodings.
func TestDecodePrintRefusesAFieldOutOfRangeOrWrittenOtherwise(t *testing.T) {
	t.Parallel()
	h := head(formSettled)
	path := func(b []byte, p string) []byte { return append(binary.AppendUvarint(b, uint64(len(p))), p...) }
	there := func(b []byte, size, nsec, mode uint64) []byte {
		b = append(b, stateThere)
		b = binary.AppendUvarint(b, size)
		b = binary.AppendVarint(b, 1)
		b = binary.AppendUvarint(b, nsec)
		b = binary.AppendUvarint(b, mode)
		b = binary.AppendUvarint(b, 1)
		b = binary.AppendUvarint(b, 2)
		b = binary.AppendVarint(b, 1)
		return binary.AppendUvarint(b, 0)
	}
	one := func(rest []byte) []byte { return append(binary.AppendUvarint(append([]byte(nil), h...), 1), rest...) }
	good := one(there(path(nil, "a"), 1, 0, 0o600))
	if _, err := DecodePrint(good); err != nil {
		t.Fatalf("a settled print of one path, written as MarshalBinary writes it: %v", err)
	}
	for _, c := range []struct {
		what string
		b    []byte
	}{
		{"a state it never writes", one(append(path(nil, "a"), 2))},
		{"a size past an int64", one(there(path(nil, "a"), 1<<63, 0, 0o600))},
		{"a nanosecond past a second", one(there(path(nil, "a"), 1, uint64(time.Second), 0o600))},
		{"a mode past 32 bits", one(there(path(nil, "a"), 1, 0, 1<<32))},
		{"more paths than bytes", append(binary.AppendUvarint(append([]byte(nil), h...), 1<<20), good[len(h)+1:]...)},
		{"a count written long", append(append(append([]byte(nil), h...), 0x81, 0x00), good[len(h)+1:]...)},
		{"a path's length past the end", one(binary.AppendUvarint(nil, 99))},
	} {
		if _, err := DecodePrint(c.b); !errors.Is(err, ErrEncoding) {
			t.Errorf("%s: DecodePrint is %v, and want ErrEncoding", c.what, err)
		}
	}
}
