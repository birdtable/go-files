package fileprint

import (
	"bytes"
	"encoding/binary"
	"errors"
	"runtime"
	"testing"
	"time"
)

// What it costs when this fails: a print taken across a read that a file changed during, or the
// zero Print, is read back from disk as one that stands, and a fact read from a file in flux is
// answered from a store until the file next changes.
func TestAPrintThatIsNotSettledIsWrittenAsMoved(t *testing.T) {
	t.Parallel()
	began := time.Now()
	young := (&files{by: map[string]info{"a": {size: 1, mod: began}}}).take(began, "a")
	if young.Settled() {
		t.Fatal("a print of a file whose time is the read's start is settled")
	}
	zero, err := Print{}.MarshalBinary()
	if err != nil {
		t.Fatalf("the zero Print's MarshalBinary: %v", err)
	}
	for _, c := range []struct {
		what string
		p    Print
	}{{"the zero Print", Print{}}, {"a print not settled", young}} {
		b, err := c.p.MarshalBinary()
		if err != nil || !bytes.Equal(b, zero) {
			t.Errorf("%s is written as %x, %v, and want the zero Print's %x", c.what, b, err, zero)
			continue
		}
		back, err := DecodePrint(b)
		if err != nil {
			t.Errorf("%s read back: %v", c.what, err)
			continue
		}
		if path, moved := back.Moved(); !moved || path != "" || back.Settled() {
			t.Errorf("%s read back: Moved %q %v, Settled %v, and want \"\" true false", c.what, path, moved, back.Settled())
		}
	}
}

// What it costs when this fails: bytes another version or system of go-files wrote, a file cut
// short, or bytes no MarshalBinary wrote are read as a print that stands, and an entry held by
// them is answered though nothing says its files are as they were.
func TestDecodePrintRefusesBytesItDoesNotWrite(t *testing.T) {
	t.Parallel()
	b, _ := Print{}.MarshalBinary()
	at := len(magic)
	for _, c := range []struct {
		what string
		b    []byte
	}{
		{"no bytes", nil},
		{"another magic", append([]byte("fileprinT\x00"), b[at:]...)},
		{"another version", splice(b, at, encodingVersion+1)},
		{"another system", append(append(append([]byte(nil), b[:at+1]...), 5, 'p', 'l', 'a', 'n', '9'), formMoved)},
		{"a form it never writes", splice(b, len(b)-1, 2)},
		{"a byte past the end", append(append([]byte(nil), b...), 0)},
		{"cut short", b[:len(b)-1]},
	} {
		p, err := DecodePrint(c.b)
		if !errors.Is(err, ErrEncoding) {
			t.Errorf("%s: DecodePrint is %v, and want ErrEncoding", c.what, err)
		}
		if _, moved := p.Moved(); !moved {
			t.Errorf("%s: DecodePrint's print has not moved, and want the zero Print", c.what)
		}
	}
}

// splice is b with the byte at i set to v, in a copy.
func splice(b []byte, i int, v byte) []byte {
	out := append([]byte(nil), b...)
	out[i] = v
	return out
}

// FuzzDecodePrint holds that DecodePrint never panics, and that bytes it reads back are the bytes
// MarshalBinary writes of what it read: one print has one encoding.
func FuzzDecodePrint(f *testing.F) {
	zero, _ := Print{}.MarshalBinary()
	f.Add(zero)
	old := time.Now().Add(-time.Hour)
	fake := &files{by: map[string]info{"/a": {size: 3, mod: old, mode: 0o600}}}
	settled, _ := fake.take(time.Now(), "/a", "/b").MarshalBinary()
	f.Add(settled)
	f.Add([]byte("fileprint\x00"))
	f.Fuzz(func(t *testing.T, b []byte) {
		p, err := DecodePrint(b)
		if err != nil {
			return
		}
		again, err := p.MarshalBinary()
		if err != nil || !bytes.Equal(again, b) {
			t.Fatalf("DecodePrint read %x, and MarshalBinary writes it back as %x, %v", b, again, err)
		}
	})
}

// What it costs when this fails: a few bytes that claim many paths make DecodePrint set aside room
// for each, about a hundred times the bytes given, and an entry on disk costs a reader far more
// memory than its size.
func TestDecodePrintMakesNoRoomForMorePathsThanItsBytesCanHold(t *testing.T) { //nolint:paralleltest // serial: it reads the process's TotalAlloc, which another test's allocations would move
	const n = 1 << 16
	b := binary.AppendUvarint(head(formSettled), n)
	b = append(b, make([]byte, n)...)
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	_, err := DecodePrint(b)
	runtime.ReadMemStats(&after)
	if !errors.Is(err, ErrEncoding) {
		t.Fatalf("DecodePrint of a count of %d paths in %d bytes is %v, and want ErrEncoding", n, n, err)
	}
	if made := after.TotalAlloc - before.TotalAlloc; made > 4*uint64(len(b)) {
		t.Errorf("DecodePrint of %d bytes claiming %d paths set aside %d bytes, and want at most %d", len(b), n, made, 4*len(b))
	}
}
