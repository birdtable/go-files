//go:build unix

package fileprint

import (
	"bytes"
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
		"/there": {size: 42, mod: old, mode: 0o640, id: sysID{dev: 1 << 40, ino: 7, change: old.Add(time.Minute)}},
	}}
	p := f.take(time.Now(), "/there", "/absent")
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
	good := one(there(path(nil, "/a"), 1, 0, 0o600))
	if _, err := DecodePrint(good); err != nil {
		t.Fatalf("a settled print of one path, written as MarshalBinary writes it: %v", err)
	}
	for _, c := range []struct {
		what string
		b    []byte
	}{
		{"a state it never writes", one(append(path(nil, "/a"), 2))},
		{"a relative path", one(there(path(nil, "a"), 1, 0, 0o600))},
		{"a size past an int64", one(there(path(nil, "/a"), 1<<63, 0, 0o600))},
		{"a nanosecond past a second", one(there(path(nil, "/a"), 1, uint64(time.Second), 0o600))},
		{"a mode past 32 bits", one(there(path(nil, "/a"), 1, 0, 1<<32))},
		{"more paths than bytes", append(binary.AppendUvarint(append([]byte(nil), h...), 1<<20), good[len(h)+1:]...)},
		{"a count written long", append(append(append([]byte(nil), h...), 0x81, 0x00), good[len(h)+1:]...)},
		{"a path's length past the end", one(binary.AppendUvarint(nil, 99))},
	} {
		if _, err := DecodePrint(c.b); !errors.Is(err, ErrEncoding) {
			t.Errorf("%s: DecodePrint is %v, and want ErrEncoding", c.what, err)
		}
	}
}

// What it costs when this fails: a print holds a relative path as it was given, and a process
// working in another folder, or this one after a chdir, stats another file by it and answers a fact
// read from the first; or the path is cleaned as text, and a link before a .. is no longer followed
// first, so the print watches another file than the read did.
func TestBeginHoldsARelativePathJoinedToTheWorkingFolderAsTheKernelReadsIt(t *testing.T) {
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "real", "sub"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join("real", "sub"), filepath.Join(dir, "l")); err != nil {
		t.Fatal(err)
	}
	// dir/x is there and new, and real/x, which l/../x names as the kernel reads it, is not.
	if err := os.WriteFile(filepath.Join(dir, "x"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	p := Begin("l/../x").Take()
	want := dir + "/l/../x"
	if got := p.Paths(); len(got) != 1 || got[0] != want {
		t.Fatalf("Begin(\"l/../x\") in %s holds %q, and want %q", dir, got, want)
	}
	if !p.Settled() || p.seen[0].there {
		t.Fatalf("l/../x is held as there %v and settled %v, and want real/x, not there: dir/x was read", p.seen[0].there, p.Settled())
	}
	b, err := p.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	back, err := DecodePrint(b)
	if err != nil {
		t.Fatalf("DecodePrint of a print Begin took of a relative path: %v", err)
	}
	t.Chdir(t.TempDir())
	if path, moved := back.Moved(); moved {
		t.Fatalf("read back in another working folder, the print has moved at %q with nothing changed", path)
	}
	if err := os.WriteFile(filepath.Join(dir, "real", "x"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if path, moved := back.Moved(); !moved || path != want {
		t.Errorf("read back in another working folder, the print has Moved %q %v once real/x is made, and want %q true", path, moved, want)
	}

	rel := (&files{by: map[string]info{}}).take(time.Now(), "x")
	zero, _ := Print{}.MarshalBinary()
	if b, err := rel.MarshalBinary(); !rel.Settled() || err != nil || !bytes.Equal(b, zero) {
		t.Errorf("a settled print holding the relative path x is written as %x, %v, and want the zero Print's %x", b, err, zero)
	}
}
