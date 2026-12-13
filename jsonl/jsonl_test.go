package jsonl_test

import (
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"math"
	"strings"
	"testing"

	"github.com/birdtable/go-files/jsonl"
)

// record is a record with a nested struct, a nested map and a list of structs.
type record struct {
	Name  string                    `json:"name"`
	Count int64                     `json:"count"`
	Inner inner                     `json:"inner"`
	Tags  map[string]map[string]int `json:"tags"`
	Items []inner                   `json:"items"`
}

type inner struct {
	Zeta  string  `json:"zeta"`
	Alpha float64 `json:"alpha"`
	Mid   bool    `json:"mid"`
}

// readAll reads every record of in into a T with opts, answering the records and Next's last
// error, io.EOF when every line was read.
func readAll[T any](in string, opts ...jsonl.ReadOption) ([]T, error) {
	r := jsonl.NewReader(strings.NewReader(in), opts...)
	var out []T
	for {
		var v T
		if err := r.Next(&v); err != nil {
			return out, err //nolint:wrapcheck // Next's error is what the tests look at, as it is
		}
		out = append(out, v)
	}
}

// What it costs when this fails: a file with a refused line is read as though the line were not
// there, or is refused with no line to look at, and a program acts on half a store or cannot say
// where its file is wrong.
func TestReadingRefusesEachBadLineByItsLine(t *testing.T) {
	t.Parallel()
	const good = `{"a":1}` + "\n"
	for _, c := range []struct {
		name, line string
		want       error // a sentinel the error matches, or nil for jsontext's syntax error
		opts       []jsonl.ReadOption
	}{
		{"a duplicate name", `{"a":1,"a":2}`, jsonl.ErrDuplicateName, nil},
		{"a duplicate name a level down", `{"a":{"b":1,"c":2,"b":3}}`, jsonl.ErrDuplicateName, nil},
		{"a duplicate name in an object in a list", `{"a":[1,{"b":1,"b":1}]}`, jsonl.ErrDuplicateName, nil},
		{"an empty line", ``, jsonl.ErrBlankLine, nil},
		{"a line of white space", " \t ", jsonl.ErrBlankLine, nil},
		{"a line of a carriage return", "\r", jsonl.ErrBlankLine, nil},
		{"a trailing comma", `{"a":1,}`, nil, nil},
		{"a trailing comma in a list", `{"a":[1,]}`, nil, nil},
		{"a value cut short", `{"a":`, nil, nil},
		{"not JSON", `a=1`, nil, nil},
		{"two values", `{"a":1}{"b":2}`, nil, nil},
		{"invalid UTF-8", "{\"a\":\"\xff\"}", nil, nil},
		{"a list", `[{"a":1}]`, jsonl.ErrNotObject, nil},
		{"a number", `1`, jsonl.ErrNotObject, nil},
		{"a string", `"a"`, jsonl.ErrNotObject, nil},
		{"null", `null`, jsonl.ErrNotObject, nil},
		{"a carriage return before the line end", `{"a":1}` + "\r", errCR, nil},
		{"a carriage return between members", `{"a":1,` + "\r" + `"b":2}`, errCR, nil},
		{"a line past MaxLine", `{"a":"` + strings.Repeat("x", 100) + `"}`, jsonl.ErrLineTooLong, []jsonl.ReadOption{jsonl.MaxLine(64)}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			r := jsonl.NewReader(strings.NewReader(good+good+c.line+"\n"+good), c.opts...)
			var v map[string]any
			for range 2 {
				if err := r.Next(&v); err != nil {
					t.Fatalf("Next of a good line = %v", err)
				}
			}
			err := r.Next(&v)
			var le *jsonl.LineError
			if !errors.As(err, &le) || le.Line != 3 {
				t.Fatalf("Next = %v, want a *LineError of line 3", err)
			}
			switch {
			case errors.Is(c.want, errCR):
				if !strings.Contains(err.Error(), "carriage return") {
					t.Fatalf("Next = %v, want the carriage return named", err)
				}
			case c.want != nil:
				if !errors.Is(err, c.want) {
					t.Fatalf("Next = %v, want it to match %v", err, c.want)
				}
			default:
				if _, ok := errors.AsType[*jsontext.SyntacticError](err); !ok {
					t.Fatalf("Next = %v, want a *jsontext.SyntacticError", err)
				}
			}
			if r.Line() != 2 {
				t.Fatalf("Line = %d after the refusal, want 2, the last record read", r.Line())
			}
			if again := r.Next(&v); again != err { //nolint:errorlint // the refusal is answered again as the same value
				t.Fatalf("Next after the refusal = %v, want the refusal again, %v", again, err)
			}
		})
	}
}

// errCR stands in the table for the refusal of a carriage return, which has no exported value.
var errCR = errors.New("carriage return")

// What it costs when this fails: a duplicate name is told apart from other invalid JSON only by
// its text, and a program that matches jsontext's value misses jsonl's.
func TestADuplicateNameMatchesJSONTextsValueToo(t *testing.T) {
	t.Parallel()
	_, err := readAll[map[string]any](`{"a":1,"a":2}` + "\n")
	if !errors.Is(err, jsonl.ErrDuplicateName) || !errors.Is(err, jsontext.ErrDuplicateName) {
		t.Fatalf("Next = %v, want it to match jsonl.ErrDuplicateName and jsontext.ErrDuplicateName", err)
	}
}

// What it costs when this fails: a line too long to hold is read whole before it is refused, and a
// file of one endless line takes all the memory there is.
func TestALineTooLongIsRefusedBeforeMoreOfItIsRead(t *testing.T) {
	t.Parallel()
	src := &endless{}
	r := jsonl.NewReader(src, jsonl.MaxLine(1000))
	var v map[string]any
	err := r.Next(&v)
	var le *jsonl.LineError
	if !errors.Is(err, jsonl.ErrLineTooLong) || !errors.As(err, &le) || le.Line != 1 {
		t.Fatalf("Next = %v, want ErrLineTooLong on line 1", err)
	}
	if src.n > 1000+64<<10 {
		t.Fatalf("Next read %d bytes of the line before refusing it, want no more than the line's limit and a buffer", src.n)
	}
}

// endless is an io.Reader of one line that never ends, counting the bytes it gave.
type endless struct{ n int }

func (e *endless) Read(p []byte) (int, error) {
	for i := range p {
		p[i] = ' '
	}
	e.n += len(p)
	return len(p), nil
}

// What it costs when this fails: a line exactly as long as the limit is refused, or one byte
// past it read.
func TestMaxLineCountsTheLineWithoutItsNewline(t *testing.T) {
	t.Parallel()
	line := `{"a":"` + strings.Repeat("x", 56) + `"}` // 64 bytes
	if got, err := readAll[map[string]any](line+"\n"+line, jsonl.MaxLine(64)); !errors.Is(err, io.EOF) || len(got) != 2 {
		t.Fatalf("a read of two 64-byte lines with MaxLine(64) = %d records, %v; want 2 and io.EOF", len(got), err)
	}
	for _, in := range []string{line + "x\n", line + "x"} {
		if _, err := readAll[map[string]any](in, jsonl.MaxLine(64)); !errors.Is(err, jsonl.ErrLineTooLong) {
			t.Fatalf("a read of a 65-byte line %q with MaxLine(64) = %v, want ErrLineTooLong", in[len(in)-2:], err)
		}
	}
	if _, err := readAll[map[string]any](`{}`+"\n", jsonl.MaxLine(0)); !errors.Is(err, jsonl.ErrLineTooLong) {
		t.Fatalf("a read with MaxLine(0) = %v, want ErrLineTooLong", err)
	}
}

// What it costs when this fails: a store read and written back changes bytes nobody changed,
// and every write is a diff.
func TestMarshalThenACanonicalReadRoundTripsByteForByte(t *testing.T) {
	t.Parallel()
	in := []record{
		{
			Name: "first", Count: 3,
			Inner: inner{Zeta: "z", Alpha: 1.5, Mid: true},
			Tags:  map[string]map[string]int{"b": {"y": 2, "x": 1}, "a": {"k": 0}},
			Items: []inner{{Zeta: "<&> ", Alpha: -0.25}, {Mid: true}},
		},
		{Name: "second", Tags: map[string]map[string]int{}},
	}
	var file bytes.Buffer
	w := jsonl.NewWriter(&file)
	for _, rec := range in {
		if err := w.Write(rec); err != nil {
			t.Fatalf("Write = %v", err)
		}
	}
	got, err := readAll[record](file.String(), jsonl.Canonical())
	if !errors.Is(err, io.EOF) || len(got) != len(in) {
		t.Fatalf("the canonical read = %d records, %v; want %d and io.EOF", len(got), err, len(in))
	}
	var again bytes.Buffer
	w = jsonl.NewWriter(&again)
	for _, rec := range got {
		if err := w.Write(rec); err != nil {
			t.Fatalf("Write = %v", err)
		}
	}
	if again.String() != file.String() {
		t.Fatalf("written again:\n%s\nwant the bytes first written:\n%s", again.String(), file.String())
	}
	raw, err := readAll[jsontext.Value](file.String(), jsonl.Canonical())
	if !errors.Is(err, io.EOF) {
		t.Fatalf("the canonical read into jsontext.Value = %v", err)
	}
	for i, v := range raw {
		line, err := jsonl.Marshal(v)
		if err != nil || !bytes.Equal(line, []byte(strings.SplitAfter(file.String(), "\n")[i])) {
			t.Fatalf("Marshal of line %d read raw = %q, %v; want the line's bytes", i+1, line, err)
		}
	}
}

// What it costs when this fails: a line written by hand or by another tool, holding <, >, & or a
// line or paragraph separator, is written back escaped, and a file read and written again is not
// the same bytes, nor what its reader wrote.
func TestHTMLCharactersAndSeparatorsAreWrittenAsThemselves(t *testing.T) {
	t.Parallel()
	const line = "{\"rule\":\"a <b> & c, caf\U000000e9, \U00002028 and \U00002029\"}\n"
	raw, err := readAll[jsontext.Value](line, jsonl.Canonical())
	if !errors.Is(err, io.EOF) || len(raw) != 1 {
		t.Fatalf("the canonical read of %q = %v", line, err)
	}
	got, err := jsonl.Marshal(raw[0])
	if err != nil || string(got) != line {
		t.Fatalf("Marshal of the line read = %q, %v; want the line's bytes, %q", got, err, line)
	}
	rec := struct {
		Rule string `json:"rule"`
	}{Rule: "a <b> & c, caf\U000000e9, \U00002028 and \U00002029"}
	if got, err := jsonl.Marshal(rec); err != nil || string(got) != line {
		t.Fatalf("Marshal of the struct = %q, %v; want %q", got, err, line)
	}
}

// What it costs when this fails: moving a field in a struct, or a field added in another
// program's order, changes every line of the file.
func TestReorderingAStructsFieldsChangesNoBytes(t *testing.T) {
	t.Parallel()
	type ab struct {
		B string `json:"b"`
		A struct {
			D int `json:"d"`
			C int `json:"c"`
		} `json:"a"`
	}
	type ba struct {
		A struct {
			C int `json:"c"`
			D int `json:"d"`
		} `json:"a"`
		B string `json:"b"`
	}
	x := ab{B: "b"}
	x.A.C, x.A.D = 1, 2
	y := ba{B: "b"}
	y.A.C, y.A.D = 1, 2
	lx, err := jsonl.Marshal(x)
	if err != nil {
		t.Fatal(err)
	}
	ly, err := jsonl.Marshal(y)
	if err != nil {
		t.Fatal(err)
	}
	if want := `{"a":{"c":1,"d":2},"b":"b"}` + "\n"; string(lx) != want || string(ly) != want {
		t.Fatalf("Marshal = %q and %q, want both %q", lx, ly, want)
	}
}

// What it costs when this fails: the line's order is not RFC 8785's, and another RFC 8785
// implementation, or jsonl's own canonical read, calls a line jsonl wrote not canonical.
func TestNamesAreSortedByTheirUTF16CodeUnits(t *testing.T) {
	t.Parallel()
	// U+E000 is EE 80 80 in UTF-8 and U+1F600 is F0 9F 98 80, so by bytes U+E000 comes first; by
	// UTF-16 code units U+1F600 is D83D DE00 and comes before U+E000.
	line, err := jsonl.Marshal(map[string]map[string]int{
		"\U0000E000": {"\U0000E000": 1, "\U0001F600": 2},
		"\U0001F600": {},
	})
	if err != nil {
		t.Fatal(err)
	}
	if want := "{\"\U0001F600\":{},\"\U0000E000\":{\"\U0001F600\":2,\"\U0000E000\":1}}\n"; string(line) != want {
		t.Fatalf("Marshal = %q, want %q", line, want)
	}
	if _, err := readAll[map[string]any](string(line), jsonl.Canonical()); !errors.Is(err, io.EOF) {
		t.Fatalf("the canonical read of Marshal's line = %v, want io.EOF", err)
	}
	byBytes := "{\"\U0000E000\":1,\"\U0001F600\":2}\n"
	if _, err := readAll[map[string]any](byBytes, jsonl.Canonical()); !errors.Is(err, jsonl.ErrNotCanonical) {
		t.Fatalf("the canonical read of %q, sorted by bytes = %v, want ErrNotCanonical", byBytes, err)
	}
}

// What it costs when this fails: an id past 2^53 is rounded on its way through the file without
// a word, and a record names another record.
func TestAnIntegerTheCanonicalFormWouldChangeIsRefused(t *testing.T) {
	t.Parallel()
	for _, v := range []any{
		map[string]int64{"id": math.MaxInt64},
		map[string]int64{"id": math.MinInt64},
		map[string]int64{"id": 1<<53 + 1},
		map[string]uint64{"id": math.MaxUint64},
		map[string]any{"a": []any{map[string]jsontext.Value{"id": jsontext.Value("12345678901234567890123")}}},
	} {
		if line, err := jsonl.Marshal(v); !errors.Is(err, jsonl.ErrInexactInteger) || line != nil {
			t.Fatalf("Marshal(%v) = %q, %v; want no line and ErrInexactInteger", v, line, err)
		}
		var file bytes.Buffer
		if err := jsonl.NewWriter(&file).Write(v); !errors.Is(err, jsonl.ErrInexactInteger) || file.Len() != 0 {
			t.Fatalf("Write(%v) = %v and %q written; want ErrInexactInteger and nothing", v, err, file.String())
		}
	}
	type kept struct {
		Top   int64   `json:"top"`
		Float float64 `json:"float"`
		Round int64   `json:"round"`
	}
	line, err := jsonl.Marshal(kept{Top: 1 << 53, Float: 1e20, Round: 1e18})
	if want := `{"float":100000000000000000000,"round":1000000000000000000,"top":9007199254740992}` + "\n"; err != nil || string(line) != want {
		t.Fatalf("Marshal = %q, %v; want %q", line, err, want)
	}
	const big = `{"id":9223372036854775807}` + "\n"
	got, err := readAll[map[string]int64](big)
	if !errors.Is(err, io.EOF) || len(got) != 1 || got[0]["id"] != math.MaxInt64 {
		t.Fatalf("a read of %q = %v, %v; want the int64 exact", big, got, err)
	}
	if _, err := readAll[map[string]int64](big, jsonl.Canonical()); !errors.Is(err, jsonl.ErrNotCanonical) {
		t.Fatalf("a canonical read of %q = %v, want ErrNotCanonical", big, err)
	}
}

// What it costs when this fails: a line a read refuses is written, and the program cannot read
// back its own file.
func TestADuplicateNameIsRefusedWhenWriting(t *testing.T) {
	t.Parallel()
	for _, v := range []any{
		dup(`{"a":1,"a":2}`),
		map[string]any{"x": dup(`{"b":{"c":1,"c":2}}`)},
		[]any{},
	} {
		var file bytes.Buffer
		err := jsonl.NewWriter(&file).Write(v)
		if _, isList := v.([]any); isList {
			if !errors.Is(err, jsonl.ErrNotObject) {
				t.Fatalf("Write of a list = %v, want ErrNotObject", err)
			}
		} else if !errors.Is(err, jsonl.ErrDuplicateName) {
			t.Fatalf("Write of %v = %v, want ErrDuplicateName", v, err)
		}
		if file.Len() != 0 {
			t.Fatalf("Write of a refused value wrote %q, want nothing", file.String())
		}
	}
}

// dup is a value whose MarshalJSON answers its own bytes as they are.
type dup string

func (d dup) MarshalJSON() ([]byte, error) { return []byte(d), nil }

// What it costs when this fails: Marshal writes a line a read refuses, a list or a number or
// null, and the file holds a line no reader takes.
func TestMarshalRefusesAValueThatIsNotAnObject(t *testing.T) {
	t.Parallel()
	var nilRecord *record
	for _, v := range []any{42, "a", []int{1}, nilRecord, nil, true} {
		if line, err := jsonl.Marshal(v); !errors.Is(err, jsonl.ErrNotObject) || line != nil {
			t.Fatalf("Marshal(%#v) = %q, %v; want ErrNotObject", v, line, err)
		}
	}
}

// What it costs when this fails: an option a caller hands Marshal, NewWriter or Decode lets a
// duplicate name in, or makes a line of several, and the line is not one a read takes.
func TestNoOptionWidensWhatIsWrittenOrRead(t *testing.T) {
	t.Parallel()
	if _, err := jsonl.Marshal(dup(`{"a":1,"a":2}`), jsontext.AllowDuplicateNames(true)); !errors.Is(err, jsonl.ErrDuplicateName) {
		t.Fatalf("Marshal with AllowDuplicateNames(true) = %v, want ErrDuplicateName", err)
	}
	line, err := jsonl.Marshal(map[string]int{"b": 1, "a": 2}, jsontext.Multiline(true), jsontext.WithIndent("  "), jsontext.SpaceAfterColon(true))
	if err != nil || string(line) != `{"a":2,"b":1}`+"\n" {
		t.Fatalf("Marshal with Multiline(true) = %q, %v; want one canonical line", line, err)
	}
	if _, err := readAll[map[string]any](`{"a":1,"a":2}`+"\n", jsonl.Decode(jsontext.AllowDuplicateNames(true))); !errors.Is(err, jsonl.ErrDuplicateName) {
		t.Fatalf("a read with Decode(AllowDuplicateNames(true)) = %v, want ErrDuplicateName", err)
	}
	if _, err := readAll[map[string]any]("{\"a\":\"\xff\"}\n", jsonl.Decode(jsontext.AllowInvalidUTF8(true))); err == nil || errors.Is(err, io.EOF) {
		t.Fatalf("a read of invalid UTF-8 with Decode(AllowInvalidUTF8(true)) = %v, want a refusal", err)
	}
}

// What it costs when this fails: a file whose last line has no newline loses its last record, or
// a canonical read takes a file another write would change.
func TestALastLineWithNoNewlineIsReadButNotCanonical(t *testing.T) {
	t.Parallel()
	in := `{"a":1}` + "\n" + `{"a":2}`
	got, err := readAll[map[string]int](in)
	if !errors.Is(err, io.EOF) || len(got) != 2 || got[1]["a"] != 2 {
		t.Fatalf("a read = %v, %v; want both records and io.EOF", got, err)
	}
	got, err = readAll[map[string]int](in, jsonl.Canonical())
	var le *jsonl.LineError
	if len(got) != 1 || !errors.Is(err, jsonl.ErrNotCanonical) || !errors.As(err, &le) || le.Line != 2 {
		t.Fatalf("a canonical read = %v, %v; want the first record and ErrNotCanonical on line 2", got, err)
	}
}

// What it costs when this fails: a canonical read takes a line another write would change, and
// the file's bytes drift on the next write.
func TestCanonicalRefusesEachLineThatIsNotItsCanonicalForm(t *testing.T) {
	t.Parallel()
	for _, line := range []string{
		`{"a": 1}`,
		` {"a":1}`,
		`{"a":1} `,
		`{"b":1,"a":2}`,
		`{"a":{"d":1,"c":2}}`,
		`{"a":[{"d":1,"c":2}]}`,
		"{\"a\":\"\\u0041\"}",
		"{\"\\u0061\":1}",
		`{"a":"\/"}`,
		`{"a":1.0}`,
		`{"a":1e2}`,
		`{"a":1E2}`,
		`{"a":-0}`,
		`{"a":0.010}`,
		`{"a":1e21}`,
		`{"id":9223372036854775807}`,
	} {
		_, err := readAll[map[string]any](line+"\n", jsonl.Canonical())
		var le *jsonl.LineError
		if !errors.Is(err, jsonl.ErrNotCanonical) || !errors.As(err, &le) || le.Line != 1 {
			t.Fatalf("a canonical read of %s = %v, want ErrNotCanonical on line 1", line, err)
		}
		if _, err := readAll[map[string]any](line + "\n"); !errors.Is(err, io.EOF) {
			t.Fatalf("a read of %s without Canonical = %v, want io.EOF", line, err)
		}
	}
	for _, line := range []string{
		`{}`,
		`{"a":1,"b":100,"c":0,"d":0.01,"e":1e+21,"f":-1.5e-7}`,
		`{"a":[{"c":2,"d":1},[],{}],"b":"<&>\n"}`,
	} {
		if _, err := readAll[map[string]any](line+"\n", jsonl.Canonical()); !errors.Is(err, io.EOF) {
			t.Fatalf("a canonical read of %s = %v, want io.EOF", line, err)
		}
	}
}

// What it costs when this fails: a program cannot refuse a field it does not know, or one it
// does not ask to refuse is refused.
func TestDecodeHandsItsOptionsToUnmarshal(t *testing.T) {
	t.Parallel()
	type known struct {
		A int `json:"a"`
	}
	const in = `{"a":1}` + "\n" + `{"a":2,"b":3}` + "\n"
	if got, err := readAll[known](in); !errors.Is(err, io.EOF) || len(got) != 2 {
		t.Fatalf("a read = %v, %v; want both records and io.EOF", got, err)
	}
	got, err := readAll[known](in, jsonl.Decode(json.RejectUnknownMembers(true)))
	var le *jsonl.LineError
	if len(got) != 1 || !errors.As(err, &le) || le.Line != 2 {
		t.Fatalf("a read with RejectUnknownMembers = %v, %v; want the first record and a refusal of line 2", got, err)
	}
}

// What it costs when this fails: a value of the wrong type reads as its zero value, or its
// refusal names no line.
func TestUnmarshalsRefusalIsALineError(t *testing.T) {
	t.Parallel()
	type known struct {
		A int `json:"a"`
	}
	_, err := readAll[known](`{"a":1}` + "\n" + `{"a":"x"}` + "\n")
	var le *jsonl.LineError
	var se *json.SemanticError
	if !errors.As(err, &le) || le.Line != 2 || !errors.As(err, &se) {
		t.Fatalf("a read = %v, want a *LineError of line 2 reaching a *json.SemanticError", err)
	}
}

// word is a string whose UnmarshalText answers an error wrapping io.EOF for "eof".
type word string

func (w *word) UnmarshalText(b []byte) error {
	if string(b) == "eof" {
		return fmt.Errorf("word ended early: %w", io.EOF)
	}
	*w = word(b)
	return nil
}

// What it costs when this fails: a record type's refusal that wraps io.EOF ends a read loop as
// though the file were done, and a program takes the records before it as the whole file.
func TestAnUnmarshalErrorWrappingEOFIsARefusalNotTheEnd(t *testing.T) {
	t.Parallel()
	type said struct {
		W word `json:"w"`
	}
	got, err := readAll[said](`{"w":"a"}` + "\n" + `{"w":"eof"}` + "\n" + `{"w":"c"}` + "\n")
	var le *jsonl.LineError
	if len(got) != 1 || errors.Is(err, io.EOF) || !errors.As(err, &le) || le.Line != 2 {
		t.Fatalf("a read = %v, %v; want the first record and a refusal of line 2 that does not match io.EOF", got, err)
	}
	if !errors.Is(le.Err, io.EOF) {
		t.Fatalf("the refusal's Err = %v, want the record type's error, which wraps io.EOF", le.Err)
	}
}

// What it costs when this fails: an error of the file's reader is answered with no line, or as
// the end of the file, and a program takes a file it read half of as whole.
func TestTheReadersErrorIsALineError(t *testing.T) {
	t.Parallel()
	broken := errors.New("broken")
	r := jsonl.NewReader(io.MultiReader(strings.NewReader(`{"a":1}`+"\n"+`{"a":`), failing{broken}))
	var v map[string]any
	if err := r.Next(&v); err != nil {
		t.Fatal(err)
	}
	err := r.Next(&v)
	var le *jsonl.LineError
	if !errors.Is(err, broken) || !errors.As(err, &le) || le.Line != 2 {
		t.Fatalf("Next = %v, want the reader's error on line 2", err)
	}
}

// failing is an io.Reader that answers only its error.
type failing struct{ err error }

func (f failing) Read([]byte) (int, error) { return 0, f.err }

// What it costs when this fails: Line names another line than the record's, and a program's
// message sends its person to the wrong line.
func TestLineNamesTheLineOfTheLastRecord(t *testing.T) {
	t.Parallel()
	r := jsonl.NewReader(strings.NewReader(`{"a":1}` + "\n" + `{"a":2}` + "\n"))
	var v map[string]any
	if r.Line() != 0 {
		t.Fatalf("Line before the first Next = %d, want 0", r.Line())
	}
	for want := 1; want <= 2; want++ {
		if err := r.Next(&v); err != nil || r.Line() != want {
			t.Fatalf("Next = %v, Line = %d; want nil and %d", err, r.Line(), want)
		}
	}
	if err := r.Next(&v); !errors.Is(err, io.EOF) || r.Line() != 2 {
		t.Fatalf("Next = %v, Line = %d; want io.EOF and 2", err, r.Line())
	}
	if err := r.Next(&v); !errors.Is(err, io.EOF) {
		t.Fatalf("Next after io.EOF = %v, want io.EOF", err)
	}
	if _, err := readAll[map[string]any](""); !errors.Is(err, io.EOF) {
		t.Fatalf("a read of nothing = %v, want io.EOF", err)
	}
}

// What it costs when this fails: a Writer goes on after a write that may have been cut short,
// and the next line joins the torn one.
func TestAWriteErrorStopsTheWriter(t *testing.T) {
	t.Parallel()
	broken := errors.New("broken")
	fw := &failWriter{err: broken}
	w := jsonl.NewWriter(fw)
	if err := w.Write(map[string]int{"a": 1}); err != broken { //nolint:errorlint // the io.Writer's error is answered as it is, not wrapped
		t.Fatalf("Write = %v, want the writer's error", err)
	}
	if err := w.Write(map[string]int{"a": 2}); err != broken || fw.calls != 1 { //nolint:errorlint // the io.Writer's error is answered again as it is
		t.Fatalf("a second Write = %v after %d writes, want the error again after 1", err, fw.calls)
	}
}

// failWriter is an io.Writer that counts its calls and answers only its error.
type failWriter struct {
	err   error
	calls int
}

func (f *failWriter) Write([]byte) (int, error) {
	f.calls++
	return 0, f.err
}

// What it costs when this fails: a Writer stops at a value it refused though it wrote nothing,
// and one bad record ends a program's file.
func TestARefusedValueWritesNothingAndTheWriterGoesOn(t *testing.T) {
	t.Parallel()
	var file bytes.Buffer
	w := jsonl.NewWriter(&file)
	if err := w.Write(42); !errors.Is(err, jsonl.ErrNotObject) {
		t.Fatalf("Write(42) = %v, want ErrNotObject", err)
	}
	if err := w.Write(map[string]int{"a": 1}); err != nil || file.String() != `{"a":1}`+"\n" {
		t.Fatalf("Write after a refusal = %v, file %q; want the one line", err, file.String())
	}
}

// What it costs when this fails: a deep record is sorted level by level, copying its tail at each,
// or not at all below some depth, and a deep line is slow to write or not canonical.
func TestADeepRecordIsSortedAtEveryDepth(t *testing.T) {
	t.Parallel()
	const depth = 2000
	var in, want strings.Builder
	for range depth {
		in.WriteString(`{"z":0,"a":[`)
		want.WriteString(`{"a":[`)
	}
	for range depth {
		in.WriteString(`]}`)
		want.WriteString(`],"z":0}`)
	}
	raw, err := readAll[jsontext.Value](in.String() + "\n")
	if !errors.Is(err, io.EOF) || len(raw) != 1 {
		t.Fatalf("a read of a deep line = %v", err)
	}
	line, err := jsonl.Marshal(raw[0])
	if err != nil || string(line) != want.String()+"\n" {
		t.Fatalf("Marshal of a deep line = %v; want each level sorted", err)
	}
}

// TestACanonicalReadRefusesTheFirstNameOutOfOrderBeforeCanonicalizing reads, under Canonical,
// lines of objects nested 9990 deep, near jsontext's depth limit, with a 4 MiB string at the
// bottom: one out of order at every level, and one out of order at the deepest level alone. Each
// is refused as not canonical, on its line, at the byte where its first name out of order ends,
// which the size of the string does not move: that offset is the count of the line's bytes the
// read took to refuse it. The same deep line in order is read. Canonicalize copies each object out
// of order at every depth, so a read that handed it these lines would do the depth times the
// line's length, 1.83 s for the first line on one core, and it names no offset.
//
// What it costs when this fails: one line of a rule file, which a pull request can bring, holds a
// canonical read for seconds of CPU, and longer the longer MaxLine is.
func TestACanonicalReadRefusesTheFirstNameOutOfOrderBeforeCanonicalizing(t *testing.T) {
	t.Parallel()
	const depth = 9990
	tail := `"` + strings.Repeat("x", 4<<20) + `"`
	nest := func(open, last, closing string) string {
		var b strings.Builder
		for range depth - 1 {
			b.WriteString(open)
		}
		b.WriteString(last)
		for range depth - 1 {
			b.WriteString(closing)
		}
		return b.String() + "\n"
	}
	for _, c := range []struct {
		name, line string
		end        int // where the first name out of order ends; 0 for a line in order
	}{
		{"out of order at every level", nest(`{"b":0,"a":`, `{"b":0,"a":`+tail+`}`, `}`), len(`{"b":0,"a"`)},
		{"out of order at the deepest level alone", nest(`{"a":`, `{"b":0,"a":`+tail+`}`, `}`), 5*(depth-1) + len(`{"b":0,"a"`)},
		{"in order", nest(`{"a":`, `{"a":`+tail+`,"b":0}`, `}`), 0},
	} {
		_, err := readAll[jsontext.Value](c.line, jsonl.Canonical())
		if c.end == 0 {
			if !errors.Is(err, io.EOF) {
				t.Errorf("%s: a canonical read = %v, want io.EOF", c.name, err)
			}
			continue
		}
		le := (*jsonl.LineError)(nil)
		want := fmt.Sprintf("line 1: %v: the member name that ends at byte %d is out of order", jsonl.ErrNotCanonical, c.end)
		if !errors.Is(err, jsonl.ErrNotCanonical) || !errors.As(err, &le) || le.Line != 1 || err.Error() != want {
			t.Errorf("%s: a canonical read = %v, want %q", c.name, err, want)
		}
	}
}
