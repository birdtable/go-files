package fileprint

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io/fs"
	"math"
	"path/filepath"
	"runtime"
	"time"
)

// encodingVersion is the version of the encoding MarshalBinary writes and DecodePrint reads. Bytes
// of another version are refused, so a print kept by an older or newer go-files is a miss.
const encodingVersion = 1

// magic leads every encoding.
const magic = "fileprint\x00"

// thisSystem names the system in every encoding, so a print one system wrote is refused on another,
// whose stats it does not hold.
const thisSystem = runtime.GOOS //nolint:forbidigo // arch.ports.1: fileprint is the platform library that holds what a stat means on each system, and names the system its encoding was written on

// The forms of an encoding: a print that has moved, which holds no path, or a settled print.
const (
	formMoved   = 0
	formSettled = 1
)

// The states of a path in a settled print: not there, or there with its stats. A settled print
// holds no path whose stat failed.
const (
	stateAbsent = 0
	stateThere  = 1
)

// ErrEncoding is DecodePrint's error for bytes that are not a print MarshalBinary wrote on this
// system at this version: bytes cut short, bytes past the end, a field out of range, a form not
// written the one way MarshalBinary writes it, another version, or another system.
var ErrEncoding = errors.New("fileprint: not a print MarshalBinary writes on this system at this version")

// MarshalBinary is the print as bytes DecodePrint reads back, so a print can be kept beside its
// fact past the process that took it. The bytes are led by a version and the system they were
// written on, and DecodePrint refuses another of either. A settled print is written with each
// path's stats; the zero Print, a print that is not settled, one of no path among them, and on
// Windows every print, are written as a print that has moved, which DecodePrint reads back as one
// that has moved at "". So is a print holding a path that is not absolute, whose stat would answer of
// whatever folder its reader works in. On Windows a print's identity is the volume serial and file
// index os.SameFile compares, which its stat does not hand out, so no print written there is ever
// read back as standing. It never fails.
func (p Print) MarshalBinary() ([]byte, error) {
	if !p.Settled() || !idEncodes || !p.absolute() {
		return head(formMoved), nil
	}
	b := head(formSettled)
	b = binary.AppendUvarint(b, uint64(len(p.seen)))
	for _, s := range p.seen {
		b = binary.AppendUvarint(b, uint64(len(s.path)))
		b = append(b, s.path...)
		if !s.there {
			b = append(b, stateAbsent)
			continue
		}
		b = append(b, stateThere)
		b = binary.AppendUvarint(b, uint64(s.size)) //nolint:gosec // G115: a stat's size is never negative, and DecodePrint refuses one past math.MaxInt64
		b = putTime(b, s.mod)
		b = binary.AppendUvarint(b, uint64(s.mode))
		b = s.id.put(b)
	}
	return b, nil
}

// absolute is whether every path the print holds is absolute.
func (p Print) absolute() bool {
	for _, s := range p.seen {
		if !filepath.IsAbs(s.path) {
			return false
		}
	}
	return true
}

func head(form byte) []byte {
	b := append([]byte(nil), magic...)
	b = append(b, encodingVersion)
	b = binary.AppendUvarint(b, uint64(len(thisSystem)))
	b = append(b, thisSystem...)
	return append(b, form)
}

func putTime(b []byte, t time.Time) []byte {
	b = binary.AppendVarint(b, t.Unix())
	return binary.AppendUvarint(b, uint64(t.Nanosecond())) //nolint:gosec // G115: Nanosecond is in [0, 1e9)
}

// DecodePrint reads back a print MarshalBinary wrote on this system at this version. Its Moved
// and Settled ask of the paths as a print Take gave does, and a print written as one that has
// moved reads back as one that has moved at "". Any other bytes are ErrEncoding and the zero
// Print, which has moved: bytes cut short or with more past their end, another version or
// system, a field out of range, a path that is not absolute, or bytes MarshalBinary would write
// otherwise.
func DecodePrint(b []byte) (Print, error) {
	p, ok := decode(b)
	if !ok {
		return Print{}, ErrEncoding
	}
	if again, err := p.MarshalBinary(); err != nil || !bytes.Equal(again, b) {
		return Print{}, ErrEncoding
	}
	return p, nil
}

func decode(b []byte) (Print, bool) {
	r := reader{b: b}
	if !bytes.HasPrefix(r.b, []byte(magic)) {
		return Print{}, false
	}
	r.b = r.b[len(magic):]
	if v, ok := r.byte(); !ok || v != encodingVersion {
		return Print{}, false
	}
	if goos, ok := r.bytes(); !ok || string(goos) != thisSystem {
		return Print{}, false
	}
	form, ok := r.byte()
	switch {
	case !ok:
		return Print{}, false
	case form == formMoved:
		return Print{}, len(r.b) == 0
	case form != formSettled:
		return Print{}, false
	}
	n, ok := r.uvarint()
	// Each path takes two bytes at the least, its length and its state, so a count past half of what
	// is left is refused before room for it is made.
	if !ok || n > uint64(len(r.b))/2 {
		return Print{}, false
	}
	p := Print{by: system(), seen: make([]seen, 0, n)}
	for range n {
		s, ok := r.seen()
		if !ok {
			return Print{}, false
		}
		p.seen = append(p.seen, s)
	}
	return p, len(r.b) == 0
}

// reader takes an encoding's fields from the front of b, each false once b is cut short.
type reader struct{ b []byte }

func (r *reader) byte() (byte, bool) {
	if len(r.b) == 0 {
		return 0, false
	}
	c := r.b[0]
	r.b = r.b[1:]
	return c, true
}

func (r *reader) uvarint() (uint64, bool) {
	v, n := binary.Uvarint(r.b)
	if n <= 0 {
		return 0, false
	}
	r.b = r.b[n:]
	return v, true
}

func (r *reader) varint() (int64, bool) {
	v, n := binary.Varint(r.b)
	if n <= 0 {
		return 0, false
	}
	r.b = r.b[n:]
	return v, true
}

func (r *reader) bytes() ([]byte, bool) {
	n, ok := r.uvarint()
	if !ok || n > uint64(len(r.b)) {
		return nil, false
	}
	out := r.b[:n]
	r.b = r.b[n:]
	return out, true
}

func (r *reader) time() (time.Time, bool) {
	sec, ok := r.varint()
	if !ok {
		return time.Time{}, false
	}
	nsec, ok := r.uvarint()
	if !ok || nsec >= uint64(time.Second) {
		return time.Time{}, false
	}
	return time.Unix(sec, int64(nsec)), true
}

func (r *reader) seen() (seen, bool) {
	path, ok := r.bytes()
	if !ok {
		return seen{}, false
	}
	s := seen{path: string(path)}
	state, ok := r.byte()
	switch {
	case !ok:
		return seen{}, false
	case state == stateAbsent:
		return s, true
	case state != stateThere:
		return seen{}, false
	}
	size, ok := r.uvarint()
	if !ok || size > math.MaxInt64 {
		return seen{}, false
	}
	mod, ok := r.time()
	if !ok {
		return seen{}, false
	}
	mode, ok := r.uvarint()
	if !ok || mode > math.MaxUint32 {
		return seen{}, false
	}
	id, ok := readID(r)
	if !ok {
		return seen{}, false
	}
	s.there, s.size, s.mod, s.mode, s.id = true, int64(size), mod, fs.FileMode(mode), id
	return s, true
}
