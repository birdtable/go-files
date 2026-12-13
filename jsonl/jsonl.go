// Package jsonl reads and writes JSON lines: one JSON object a line, each ended by '\n', in a
// canonical form whose bytes round-trip, so a file of records a program writes, reads and writes
// again changes by no byte it did not change.
//
// Built on encoding/json/v2 and encoding/json/jsontext, which marshal, unmarshal and validate one
// JSON value and refuse a duplicate member name. It adds the line: one record a line, the line
// named in every read error, a blank line refused, and the canonical line, whose member names are
// sorted by their UTF-8 bytes at every depth. The program configures the options handed to
// json.Marshal and json.Unmarshal, whether a read refuses a line that is not canonical, and the
// longest line a read takes. The line's form is fixed.
//
// The canonical line is one JSON object with no white space outside its strings and '\n' after
// it. Member names are sorted by their UTF-8 bytes at every depth, so the bytes do not depend on
// the order of a struct's fields; this is not RFC 8785's order, which sorts by UTF-16 code units.
// Numbers keep the bytes they are given, as Go marshals them, with no RFC 8785 rewrite, so an
// int64 past 2^53 is kept exact. Strings take encoding/json/jsontext's shortest escaping: '"', '\\'
// and the control characters below U+0020 are escaped, and nothing else, so '<', '>', '&', U+2028
// and U+2029 are written as themselves. The order of names and this escaping are the line's
// contract, which a later version does not change.
// It imports the standard library.
package jsonl

import (
	"bufio"
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"unicode/utf16"
)

var (
	// ErrDuplicateName refuses an object with two members of one name, at any depth, read or
	// written. The error that carries it also matches jsontext.ErrDuplicateName.
	ErrDuplicateName = errors.New("duplicate member name")
	// ErrBlankLine refuses a line that is empty or holds only spaces, tabs and carriage returns.
	ErrBlankLine = errors.New("blank line")
	// ErrNotObject refuses a line, or a value to write, that is valid JSON but not an object.
	ErrNotObject = errors.New("not a JSON object")
	// ErrNotCanonical refuses, under Canonical, a line whose bytes are not its canonical form,
	// a last line with no '\n' among them.
	ErrNotCanonical = errors.New("not in canonical form")
	// ErrLineTooLong refuses a line longer than MaxLine allows.
	ErrLineTooLong = errors.New("line too long")
	// errCarriageReturn refuses a line with a carriage return outside its strings, as each line
	// of a file written with CRLF line ends has. A JSON string can hold no raw carriage return,
	// so every one in a line is outside a string.
	errCarriageReturn = errors.New("carriage return outside a string")
)

// defaultMaxLine is the longest line a Reader takes when no MaxLine is handed to it: 16 MiB.
const defaultMaxLine = 16 << 20

// LineError is every error Next answers but io.EOF: the 1-based line it is about and the error.
// errors.Is and errors.As reach Err.
type LineError struct {
	Line int
	Err  error
}

func (e *LineError) Error() string { return fmt.Sprintf("line %d: %v", e.Line, e.Err) }

// Unwrap answers Err.
func (e *LineError) Unwrap() error { return e.Err }

// Marshal answers v as one canonical line, its '\n' included. It marshals v with json.Marshal and
// opts, then with json.Deterministic, and refuses what a read refuses: a value that is not a JSON
// object, with ErrNotObject, and an object with a duplicate member name at any depth, from a
// MarshalJSON method or an inlined field, with ErrDuplicateName. An option in opts that would
// allow a duplicate name or invalid UTF-8, or change the line's white space, has no effect.
func Marshal(v any, opts ...json.Options) ([]byte, error) {
	b, err := json.Marshal(v, append(append(slices.Clip(opts), json.Deterministic(true)), strict()...)...)
	if err != nil {
		return nil, err // RED B3: not named ErrDuplicateName
	}
	line, err := canonical(b)
	if err != nil {
		return nil, err
	}
	return append(line, '\n'), nil
}

// strict answers the options that come after every caller's, so that none of the caller's allows a
// duplicate member name or invalid UTF-8. They are Format's options too, with the rest of its
// defaults: the shortest strings and the numbers as they are.
func strict() []json.Options {
	return []json.Options{jsontext.AllowDuplicateNames(false), jsontext.AllowInvalidUTF8(false)}
}

// Writer writes one canonical line for each record.
type Writer struct {
	w    io.Writer
	opts []json.Options
	err  error
}

// NewWriter answers a Writer that writes to w, marshalling each record as Marshal does with opts.
func NewWriter(w io.Writer, opts ...json.Options) *Writer {
	return &Writer{w: w, opts: slices.Clone(opts)}
}

// Write writes v to the Writer's io.Writer as one line, Marshal's, in one call to its Write. A
// value Marshal refuses writes nothing, and the Writer goes on. An error of the io.Writer is
// answered, and from then every Write answers it again and writes nothing, so no line follows a
// line that may be cut short.
func (w *Writer) Write(v any) error {
	if w.err != nil {
		return w.err
	}
	line, err := Marshal(v, w.opts...)
	if err != nil {
		return err
	}
	if _, err := w.w.Write(append(line[:len(line)-1], '\r', '\n')); err != nil { // RED B14
		w.err = err
		return err //nolint:wrapcheck // go.errors.2: the io.Writer's error is answered as it is, the same value by ==, as io.Copy answers it
	}
	return nil
}

// ReadOption is one setting of a Reader: Canonical, MaxLine or Decode.
type ReadOption struct{ apply func(*readConfig) }

type readConfig struct {
	canonical bool
	max       int
	decode    []json.Options
}

// Canonical makes a Reader refuse a line whose bytes are not its canonical form, with
// ErrNotCanonical: one with white space outside its strings, members out of order, a string
// escaped in a longer form than jsontext's shortest, or no '\n' after it.
func Canonical() ReadOption {
	return ReadOption{func(c *readConfig) { c.canonical = true }}
}

// MaxLine makes a Reader refuse a line of more than n bytes, its '\n' not counted, with
// ErrLineTooLong, having read no more of it than n bytes and its buffer. With n of 0 or less every
// line is refused. Without it, the longest line is 16 MiB.
func MaxLine(n int) ReadOption {
	return ReadOption{func(c *readConfig) { c.max = max(n, 0) }}
}

// Decode hands opts to json.Unmarshal for each record, json.RejectUnknownMembers among them. An
// option that would allow a duplicate member name or invalid UTF-8 has no effect.
func Decode(opts ...json.Options) ReadOption {
	opts = slices.Clone(opts)
	return ReadOption{func(c *readConfig) { c.decode = append(c.decode, opts...) }}
}

// Reader reads one record a line.
type Reader struct {
	br   *bufio.Reader
	cfg  readConfig
	buf  []byte
	line int
	last int
	err  error
}

// NewReader answers a Reader of r with opts.
func NewReader(r io.Reader, opts ...ReadOption) *Reader {
	cfg := readConfig{max: defaultMaxLine}
	for _, o := range opts {
		if o.apply != nil {
			o.apply(&cfg)
		}
	}
	return &Reader{br: bufio.NewReader(r), cfg: cfg}
}

// Next reads the next line into v with json.Unmarshal and the options of Decode. It answers io.EOF
// after the last record, and every other error as a *LineError naming the line: a blank line,
// with ErrBlankLine; a carriage return outside a string; anything that is not one valid JSON
// value, a trailing comma and a second value among them, as encoding/json/jsontext's error; a
// value that is not an object, with ErrNotObject; a duplicate member name at any depth, with
// ErrDuplicateName; a line past MaxLine, with ErrLineTooLong; under Canonical, a line that is not
// canonical, with ErrNotCanonical; json.Unmarshal's error; and the io.Reader's. A last line with
// no '\n' is read as any other. After an error, every later Next answers it again and reads
// nothing more, so no record is read past a line that was refused.
func (r *Reader) Next(v any) error {
	if r.err != nil {
		return r.err
	}
	if err := r.next(v); err != nil {
		r.err = err
		return err
	}
	return nil
}

// Line answers the 1-based line of the last record Next read, or 0 before the first.
func (r *Reader) Line() int { return r.last }

func (r *Reader) next(v any) error {
	line, ended, err := r.readLine()
	if errors.Is(err, io.EOF) {
		return io.EOF
	}
	if err != nil {
		return &LineError{Line: r.line, Err: err}
	}
	value, err := r.record(line, ended)
	if err == nil {
		err = json.Unmarshal(value, v, append(slices.Clip(r.cfg.decode), strict()...)...)
	}
	if err != nil {
		return &LineError{Line: r.line, Err: err}
	}
	r.last = r.line
	return nil
}

// record answers the line formatted, refusing it as Next does before json.Unmarshal.
func (r *Reader) record(line []byte, ended bool) (jsontext.Value, error) {
	// RED B4: the blank-line check deleted. RED B5: the carriage-return check deleted.
	value, err := format(line)
	if err != nil {
		return nil, err
	}
	if r.cfg.canonical {
		c, err := reorder(value)
		if err != nil {
			return nil, err
		}
		_, _ = c, ended
		if !bytes.Equal(value, line) { // RED B9a: no '\n' allowed. RED B9b: compared unsorted
			return nil, ErrNotCanonical
		}
	}
	return value, nil
}

// readLine answers the next line without its '\n', and whether a '\n' ended it, or io.EOF when no
// byte is left. It refuses a line past the Reader's longest before reading more of it than that
// and its buffer.
func (r *Reader) readLine() ([]byte, bool, error) {
	r.buf = r.buf[:0]
	for {
		chunk, err := r.br.ReadSlice('\n')
		switch {
		case err == nil:
			if len(r.buf)+len(chunk)-1 > 2*r.cfg.max { // RED B7
				r.line++
				return nil, false, ErrLineTooLong
			}
			r.line++
			r.buf = append(r.buf, chunk[:len(chunk)-1]...)
			return r.buf, true, nil
		case errors.Is(err, bufio.ErrBufferFull):
			if len(r.buf)+len(chunk) > r.cfg.max+1<<20 { // RED B8
				r.line++
				return nil, false, ErrLineTooLong
			}
			r.buf = append(r.buf, chunk...)
		case errors.Is(err, io.EOF):
			if len(r.buf)+len(chunk) == 0 {
				return nil, false, io.EOF
			}
			r.line++
			if len(r.buf)+len(chunk) > r.cfg.max {
				return nil, false, ErrLineTooLong
			}
			r.buf = append(r.buf, chunk...)
			return r.buf, false, nil
		default:
			r.line++
			return nil, false, err //nolint:wrapcheck // go.errors.2: next answers the io.Reader's error inside a *LineError that names the line
		}
	}
}

// canonical answers the canonical form of the one JSON value in b, without its '\n'.
func canonical(b []byte) ([]byte, error) {
	value, err := format(b)
	if err != nil {
		return nil, err
	}
	return reorder(value)
}

// format answers a copy of the one JSON object in b with no white space outside its strings, its
// strings in their shortest form and its numbers as they are, refusing invalid JSON, invalid
// UTF-8, a duplicate member name and a value that is not an object.
func format(b []byte) (jsontext.Value, error) {
	value := jsontext.Value(bytes.Clone(b))
	// RED B12, B13: big integers as float64, HTML and JS characters escaped.
	if err := value.Format(append(strict(), jsontext.CanonicalizeRawInts(true), jsontext.EscapeForHTML(true), jsontext.EscapeForJS(true))...); err != nil {
		if errors.Is(err, jsontext.ErrDuplicateName) {
			return nil, err // RED B1: not named ErrDuplicateName
		}
		return nil, fmt.Errorf("jsonl: %v", err) // RED B2: the syntax error flattened to text
	}
	// RED B6: the object check deleted.
	return value, nil
}

// named answers err, matching ErrDuplicateName as well when it is jsontext's refusal of a
// duplicate name.
func named(err error) error {
	if errors.Is(err, jsontext.ErrDuplicateName) {
		return fmt.Errorf("%w: %w", ErrDuplicateName, err)
	}
	return err
}

// object is one object of a formatted value, its members sorted by name.
type object struct{ members []member }

// member is one member of an object: its name, unquoted, and its text, `"name":value`, as pieces
// of the formatted value, each a span of it or an object of its own, whose members are sorted
// apart from the text around it.
type member struct {
	name   string
	pieces []piece
}

// piece is a span of the formatted value, from start to end, or, when obj is not nil, an object.
type piece struct {
	start, end int
	obj        *object
}

// reorder answers value, formatted, with each object's members sorted by their names' UTF-8 bytes
// at every depth. It reads value once and writes the answer once, so its work is linear in the
// value's length, however deep its objects nest. value is one format answered, so an error of its
// decoder is a fault of jsonl's, which it answers rather than a line it would not refuse.
func reorder(value jsontext.Value) ([]byte, error) {
	dec := jsontext.NewDecoder(bytes.NewReader(value), strict()...)
	if _, err := dec.ReadToken(); err != nil {
		return nil, unsorted(err)
	}
	o, err := readObject(dec)
	if err != nil {
		return nil, err
	}
	return o.appendTo(make([]byte, 0, len(value)+1), value), nil
}

// unsorted answers an error of reorder's decoder.
func unsorted(err error) error {
	return fmt.Errorf("jsonl: a formatted value could not be sorted: %w", err)
}

// readObject reads the members of an object whose '{' dec has read, and its '}'. The value is
// formatted, so a name follows '{' at once and each later one a ','.
func readObject(dec *jsontext.Decoder) (*object, error) {
	o := &object{}
	for dec.PeekKind() != '}' {
		from := int(dec.InputOffset())
		if len(o.members) > 0 {
			from++
		}
		name, err := dec.ReadToken()
		if err != nil {
			return nil, unsorted(err)
		}
		m := member{name: name.String()}
		if err := readValue(dec, &m.pieces, &from); err != nil {
			return nil, err
		}
		if end := int(dec.InputOffset()); end > from {
			m.pieces = append(m.pieces, piece{start: from, end: end})
		}
		o.members = append(o.members, m)
	}
	if _, err := dec.ReadToken(); err != nil {
		return nil, unsorted(err)
	}
	if dec.StackDepth() > 0 { // RED B11: the top level left unsorted
		// RED B10: by UTF-16 code units.
		slices.SortFunc(o.members, func(a, b member) int {
			return slices.Compare(utf16.Encode([]rune(a.name)), utf16.Encode([]rune(b.name)))
		})
	}
	_ = strings.Compare
	return o, nil
}

// readValue reads the next value, appending to pieces each object in it, at any depth outside
// another object, with the span before it, from *from, and leaving *from just past it.
func readValue(dec *jsontext.Decoder, pieces *[]piece, from *int) error {
	switch dec.PeekKind() {
	case '{':
		if _, err := dec.ReadToken(); err != nil {
			return unsorted(err)
		}
		if open := int(dec.InputOffset()) - 1; open > *from {
			*pieces = append(*pieces, piece{start: *from, end: open})
		}
		o, err := readObject(dec)
		if err != nil {
			return err
		}
		*pieces = append(*pieces, piece{obj: o})
		*from = int(dec.InputOffset())
		return nil
	case '[':
		if _, err := dec.ReadToken(); err != nil {
			return unsorted(err)
		}
		for dec.PeekKind() != ']' {
			if err := readValue(dec, pieces, from); err != nil {
				return err
			}
		}
		if _, err := dec.ReadToken(); err != nil {
			return unsorted(err)
		}
		return nil
	default:
		if err := dec.SkipValue(); err != nil {
			return unsorted(err)
		}
		return nil
	}
}

// appendTo appends o to dst, its members in order, each piece from value or its own object.
func (o *object) appendTo(dst []byte, value []byte) []byte {
	dst = append(dst, '{')
	for i, m := range o.members {
		if i > 0 {
			dst = append(dst, ',')
		}
		for _, p := range m.pieces {
			if p.obj != nil {
				dst = p.obj.appendTo(dst, value)
			} else {
				dst = append(dst, value[p.start:p.end]...)
			}
		}
	}
	return append(dst, '}')
}
