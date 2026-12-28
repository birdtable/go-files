// Package jsonl reads and writes JSON lines: one JSON object a line, each ended by '\n', in a
// canonical form whose bytes round-trip, so a file of records a program writes, reads and writes
// again changes by no byte it did not change.
//
// Built on encoding/json/v2 and encoding/json/jsontext, which marshal, unmarshal, validate and
// canonicalize one JSON value and refuse a duplicate member name. It adds the line: one record a
// line, the line named in every read error, the member named where one is refused, a blank line
// refused, and the canonical line. The program configures the options handed to json.Marshal and
// json.Unmarshal, whether a read refuses a line that is not canonical, and the longest line a read
// takes. The line's form is fixed.
//
// The canonical line is one JSON object in RFC 8785's form, as jsontext.Value.Canonicalize writes
// it, with '\n' after it: no white space outside its strings, member names sorted by their UTF-16
// code units at every depth, so the bytes do not depend on the order of a struct's fields, and each
// number in the form RFC 8785 gives an IEEE 754 double: the fewest digits that give the float64
// nearest to it, so digits past a float64's own are not kept, and 0.10000000000000000001 is written
// as 0.1. Writing an integer, with no point and no exponent, that this form would write with other
// digits, as it writes most past ±2^53, is refused, and so is a number ErrNumber names. Strings take
// the shortest escaping: '"', '\\' and the control characters below U+0020 are escaped, and nothing
// else, so '<', '>', '&', U+2028 and U+2029 are written as themselves. This form is the line's
// contract, which a later version does not change.
// It imports the standard library.
package jsonl

import (
	"bufio"
	"bytes"
	"cmp"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"unicode/utf16"
	"unicode/utf8"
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
	// ErrInexactInteger refuses a value to write with an integer that RFC 8785's form would write
	// with other digits, since that form holds every number as an IEEE 754 double: an int64 of
	// 2^63-1 among them, and most integers past ±2^53.
	ErrInexactInteger = errors.New("integer RFC 8785 would write with other digits")
	// ErrNumber refuses a number written with a point or an exponent, whatever its value, that has
	// more than 800 digits before its point, or before its exponent where it has no point; and one
	// other than zero whose exponent has more than five digits, leading zeros aside. Marshal and
	// Next refuse both. Marshal also refuses with it a number past the largest float64, and one
	// other than zero whose nearest float64 is 0; Next leaves those two to json.Unmarshal. A whole
	// number written with no point and no exponent never matches it.
	ErrNumber = errors.New("number too long, too large or too small")
	// errCarriageReturn refuses a line with a carriage return outside its strings, as each line
	// of a file written with CRLF line ends has. A JSON string can hold no raw carriage return,
	// so every one in a line is outside a string.
	errCarriageReturn = errors.New("carriage return outside a string")
)

// defaultMaxLine is the longest line a Reader takes when no MaxLine is handed to it: 16 MiB.
const defaultMaxLine = 16 << 20

// LineError is every error Next answers but io.EOF: the 1-based line it is about and the error.
// errors.Is and errors.As reach Err, but errors.Is never matches io.EOF, so a refused line is never
// taken for the end of the records, whatever error its io.Reader or json.Unmarshal wrapped.
type LineError struct {
	Line int
	Err  error
}

func (e *LineError) Error() string { return fmt.Sprintf("line %d: %v", e.Line, e.Err) }

// Is answers whether Err matches target, and false for io.EOF.
func (e *LineError) Is(target error) bool {
	return target != io.EOF && errors.Is(e.Err, target)
}

// As answers whether Err matches target, setting target as errors.As does.
func (e *LineError) As(target any) bool { return errors.As(e.Err, target) }

// MemberError is the refusal of an object for one of its members, and names it: every error of
// this package that matches ErrDuplicateName, ErrInexactInteger, ErrNumber or ErrNotCanonical holds
// one, which errors.As finds, and no other refusal of this package's own does.
type MemberError struct {
	// Member is the path to the member from the top of the line: the names of the members it is
	// inside, outermost first, then its own. An index of a list on the way is left out, so each
	// element is a member's name, "0" too. The names are the file's own text, whole and unescaped,
	// for whoever prints them to judge; no value of the line is among them. It is the member named
	// twice, the one that holds the number, itself or in a list, or the first member out of order.
	// Where several hold such a number it is the first in the canonical order from Marshal, and the
	// first in the line from Next. It is empty where none is known: a line that is not canonical for
	// its white space, a string, a number or its missing '\n', and a value whose own MarshalJSON
	// names a member twice in a way Marshal cannot place.
	Member []string
	// Err is the refusal.
	Err error
}

func (e *MemberError) Error() string { return e.Err.Error() }

// Unwrap answers Err.
func (e *MemberError) Unwrap() error { return e.Err }

// Marshal answers v as one canonical line, its '\n' included. It marshals v with json.Marshal and
// opts, and refuses what a read refuses: a value that is not a JSON object, with ErrNotObject, and
// an object with a duplicate member name at any depth, from a MarshalJSON method or an inlined
// field, with ErrDuplicateName. It refuses an integer the canonical form would write with other
// digits, with ErrInexactInteger, and with ErrNumber a number written with a point or an exponent
// that has more than 800 digits before them, that is not zero and has an exponent of more than five
// digits, that is past the largest float64, or that is not zero and has 0 for its nearest float64.
// The last three are a *MemberError, which names the member. An option in opts that would allow a
// duplicate name or invalid UTF-8, or change the line's form or a number handed in as raw JSON, has
// no effect. After a duplicate name Marshal marshals v once more, to find where the name stands.
func Marshal(v any, opts ...json.Options) ([]byte, error) {
	b, err := json.Marshal(v, append(append(slices.Clip(opts), strict()...), asWritten()...)...)
	if errors.Is(err, jsontext.ErrDuplicateName) {
		return nil, &MemberError{Member: twice(v, opts), Err: fmt.Errorf("%w: %w", ErrDuplicateName, err)}
	}
	if err != nil {
		return nil, err //nolint:wrapcheck // go.errors.2: json.Marshal's error is answered as it is, its text with it, as it names the value it stopped at
	}
	if holds(b, notHeld) {
		sorted, err := canonical(b, asWritten()...)
		if err != nil {
			return nil, err
		}
		return nil, &MemberError{Member: holder(sorted, notHeld), Err: ErrNumber}
	}
	exact, err := canonical(b, jsontext.CanonicalizeRawInts(false))
	if err != nil {
		return nil, err
	}
	line, err := canonical(exact)
	if err != nil {
		return nil, err
	}
	if !bytes.Equal(line, exact) {
		return nil, &MemberError{Member: rewritten(exact, line), Err: ErrInexactInteger}
	}
	return append(line, '\n'), nil
}

// twice answers the names on the way to the member v names twice, from v marshalled with that
// allowed. json.Marshal's own error may count its pointer from a value inside v, so it is not
// followed: jsontext's, over the whole object, is. Where that marshal fails too, as for a
// MarshalJSON method that calls json.Marshal itself, twice answers nil.
func twice(v any, opts []json.Options) []string {
	b, err := json.Marshal(v, append(append(slices.Clip(opts), strict()...), jsontext.AllowDuplicateNames(true))...)
	if err != nil {
		return nil
	}
	_, err = canonical(b)
	if e, ok := errors.AsType[*MemberError](err); ok {
		return e.Member
	}
	return nil
}

// strict answers the options that come after every caller's, so that none of the caller's allows a
// duplicate member name or invalid UTF-8. They are Format's and Canonicalize's options too, with
// the rest of their defaults: the shortest strings among them.
func strict() []json.Options {
	return []json.Options{jsontext.AllowDuplicateNames(false), jsontext.AllowInvalidUTF8(false)}
}

// asWritten answers the options that keep each number handed in as raw JSON as it is written, for
// Marshal's checks of it.
func asWritten() []json.Options {
	return []json.Options{jsontext.CanonicalizeRawInts(false), jsontext.CanonicalizeRawFloats(false)}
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
	if _, err := w.w.Write(line); err != nil {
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
// escaped in a longer form than the shortest, a number in another form than RFC 8785's, or no
// '\n' after it. A line it takes is written again with the same bytes.
//
// A line's member order is checked first, in one pass over its tokens, and the first name out of
// order is refused there, naming the byte offset where it ends. Only a line in order goes on to
// jsontext.Value.Canonicalize, for its numbers and strings: Canonicalize copies each object out of
// order at every depth, so on a line of deep objects out of order its work would be the depth
// times the line's length, and a line comes from whoever wrote the file.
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
// canonical, with ErrNotCanonical; without it, a number written with a point or an exponent that
// has more than 800 digits before them, or that is not zero and has an exponent of more than five
// digits, with ErrNumber, whatever v is; json.Unmarshal's error; and the io.Reader's. The
// *LineError of a duplicate name, such a number or a line that is not canonical holds a
// *MemberError, which names the member where one is known. A last line with no '\n' is read as any
// other. After an error, every later Next answers it again and reads nothing more, so no record is
// read past a line that was refused. Hand Next a new value for each record: json.Unmarshal merges a
// line into a map or struct that holds members already, so one the line does not name keeps the last
// record's.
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
	if len(bytes.Trim(line, " \t\r")) == 0 {
		return nil, ErrBlankLine
	}
	if bytes.IndexByte(line, '\r') >= 0 {
		return nil, errCarriageReturn
	}
	if !r.cfg.canonical {
		value, err := format(line)
		if err != nil {
			return nil, err
		}
		if holds(value, tooLong) {
			return nil, &MemberError{Member: holder(value, tooLong), Err: ErrNumber}
		}
		return value, nil
	}
	if err := inOrder(line); err != nil {
		return nil, err
	}
	value, err := canonical(line)
	if err != nil {
		return nil, err
	}
	if !ended || !bytes.Equal(value, line) {
		return nil, &MemberError{Err: ErrNotCanonical}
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
			if len(r.buf)+len(chunk)-1 > r.cfg.max {
				r.line++
				return nil, false, ErrLineTooLong
			}
			r.line++
			r.buf = append(r.buf, chunk[:len(chunk)-1]...)
			return r.buf, true, nil
		case errors.Is(err, bufio.ErrBufferFull):
			if len(r.buf)+len(chunk) > r.cfg.max {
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

// canonical answers a copy of the one JSON object in b in RFC 8785's form, without its '\n',
// refusing invalid JSON, invalid UTF-8, a duplicate member name and a value that is not an object.
// opts come before strict's, as Marshal's CanonicalizeRawInts(false) does.
func canonical(b []byte, opts ...json.Options) (jsontext.Value, error) {
	value := jsontext.Value(bytes.Clone(b))
	if err := value.Canonicalize(append(opts, strict()...)...); err != nil {
		return nil, named(err, b)
	}
	if value.Kind() != '{' {
		return nil, ErrNotObject
	}
	return value, nil
}

// format answers a copy of the one JSON object in b with no white space outside its strings, its
// strings in their shortest form and its numbers as they are, refusing as canonical does.
func format(b []byte) (jsontext.Value, error) {
	value := jsontext.Value(bytes.Clone(b))
	if err := value.Format(strict()...); err != nil {
		return nil, named(err, b)
	}
	if value.Kind() != '{' {
		return nil, ErrNotObject
	}
	return value, nil
}

// inOrder refuses, with ErrNotCanonical and the byte offset where the name ends, the first member name of
// line that does not follow its object's last one in RFC 8785's order, by UTF-16 code units. It is
// one pass over line's tokens, which keeps the last name of each open object, and it stops at the
// first name out of order. Canonicalize copies each object out of order, at every depth, so on a
// line of deep objects out of order its work is the depth times the line's length; a canonical
// read runs it only on a line this has passed, where it copies nothing. A line this cannot decode
// is left to canonical, which names its refusal.
func inOrder(line []byte) error {
	dec := jsontext.NewDecoder(bytes.NewReader(line), strict()...)
	var last []string // the last name of each open object; "" before its first
	for {
		tok, err := dec.ReadToken()
		if err != nil {
			return nil //nolint:nilerr // canonical decodes the line again and names its refusal
		}
		if tok.Kind() == '{' {
			last = append(last, "")
			continue
		}
		if tok.Kind() == '}' {
			last = last[:len(last)-1]
			continue
		}
		depth := dec.StackDepth()
		kind, n := dec.StackIndex(depth)
		// In an object, a name is the token that leaves an odd count of its names and values read.
		if kind != '{' || n%2 == 0 {
			continue
		}
		name := tok.String()
		if n > 1 && compareUTF16(last[len(last)-1], name) >= 0 {
			return &MemberError{
				Member: names(line, dec.StackPointer(), 1),
				Err:    fmt.Errorf("%w: the member name that ends at byte %d is out of order", ErrNotCanonical, dec.InputOffset()),
			}
		}
		last[len(last)-1] = name
	}
}

// compareUTF16 compares a and b, valid UTF-8, by their UTF-16 code units, as RFC 8785 orders
// member names.
func compareUTF16(a, b string) int {
	for a != "" && b != "" {
		ra, na := utf8.DecodeRuneInString(a)
		rb, nb := utf8.DecodeRuneInString(b)
		if ra != rb {
			return cmp.Compare(units(ra), units(rb))
		}
		a, b = a[na:], b[nb:]
	}
	return cmp.Compare(len(a), len(b))
}

// units answers r's UTF-16 code units as one number whose order is theirs: a rune past U+FFFF is
// its surrogate pair, high unit first, and any other its own unit, shifted to compare as a high one.
func units(r rune) uint32 {
	if r > 0xFFFF {
		hi, lo := utf16.EncodeRune(r)
		return uint32(hi)<<16 | uint32(lo) //nolint:gosec // G115: a surrogate is under 0x10000
	}
	return uint32(r) << 16 //nolint:gosec // G115: r is under 0x10000
}

// named answers err, and where it is jsontext's refusal of a duplicate name in b, a MemberError
// that matches ErrDuplicateName as well.
func named(err error, b []byte) error {
	if !errors.Is(err, jsontext.ErrDuplicateName) {
		return err
	}
	e := &MemberError{Err: fmt.Errorf("%w: %w", ErrDuplicateName, err)}
	if s, ok := errors.AsType[*jsontext.SyntacticError](err); ok {
		e.Member = names(b, s.JSONPointer, 2)
	}
	return e
}

// rewritten answers the names on the way to the first number of exact, a canonical line but for
// its integers, that line, its canonical form, writes with other digits.
func rewritten(exact, line []byte) []string {
	was, is := jsontext.NewDecoder(bytes.NewReader(exact)), jsontext.NewDecoder(bytes.NewReader(line))
	for {
		a, err := was.ReadToken()
		if err != nil {
			return nil
		}
		b, err := is.ReadToken()
		if err != nil {
			return nil
		}
		if a.Kind() == '0' && a.String() != b.String() {
			return names(exact, was.StackPointer(), 1)
		}
	}
}

// names answers the member names on the way to p in b, the indexes of lists left out. A pointer
// writes the index 0 and the name "0" alike, so p is followed through b, which says which each is.
// The last name is the times-th of that name in its object. Where b does not lead so, names
// answers nil. It is one pass.
func names(b []byte, p jsontext.Pointer, times int) []string {
	dec := jsontext.NewDecoder(bytes.NewReader(b), jsontext.AllowDuplicateNames(true))
	way := slices.Collect(p.Tokens())
	var out []string
	for i, step := range way {
		nth := 1
		if i == len(way)-1 {
			nth = times
		}
		open, err := dec.ReadToken()
		switch {
		case err != nil:
			return nil
		case open.Kind() == '[' && toIndex(dec, step):
		case open.Kind() == '{' && toName(dec, step, nth):
			out = append(out, step)
		default:
			return nil
		}
	}
	return out
}

// toIndex reads dec, in a list just opened, up to the element at index, and answers whether it
// could.
func toIndex(dec *jsontext.Decoder, index string) bool {
	n, err := strconv.Atoi(index)
	if err != nil {
		return false
	}
	for range n {
		if dec.SkipValue() != nil {
			return false
		}
	}
	return true
}

// toName reads dec, in an object just opened, through the nth member name that is name, and
// answers whether there is one.
func toName(dec *jsontext.Decoder, name string, nth int) bool {
	for {
		tok, err := dec.ReadToken()
		if err != nil || tok.Kind() != '"' {
			return false
		}
		if tok.String() == name {
			nth--
		}
		if nth == 0 {
			return true
		}
		if dec.SkipValue() != nil {
			return false
		}
	}
}
