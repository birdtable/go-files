package jsonl_test

import (
	"bytes"
	jsonv1 "encoding/json"
	"encoding/json/jsontext"
	"errors"
	"io"
	"math/big"
	"strings"
	"testing"

	"github.com/birdtable/go-files/jsonl"
)

// half is 1 and 2^-53 without its point: 54 digits, whose value with the point after the first lies
// midway between 1 and the next float64, 1.0000000000000002.
const half = "100000000000000011102230246251565404236316680908203125"

// zeros answers n zeros.
func zeros(n int) string { return strings.Repeat("0", n) }

// brief answers num for a message, cut to its first and last bytes where it is long.
func brief(num string) string {
	if len(num) <= 80 {
		return num
	}
	return num[:40] + "..." + num[len(num)-40:]
}

// nearest answers the float64 nearest to num, from num as a fraction of whole numbers.
func nearest(t *testing.T, num string) float64 {
	t.Helper()
	r, ok := new(big.Rat).SetString(num)
	if !ok {
		t.Fatalf("%s is not a number", brief(num))
	}
	f, _ := r.Float64()
	return f
}

// raws answers an object whose member "a" is num, by each way a program hands Marshal a number as
// text: raw JSON, a MarshalJSON method and encoding/json's Number.
func raws(num string) map[string]any {
	return map[string]any{
		"jsontext.Value": map[string]jsontext.Value{"a": jsontext.Value(num)},
		"MarshalJSON":    dup(`{"a":` + num + `}`),
		"json.Number":    map[string]jsonv1.Number{"a": jsonv1.Number(num)},
	}
}

// read is each number both calls take, and the text Marshal writes for it.
func read() map[string]string {
	return map[string]string{
		half + zeros(746) + "e-799":                 "1", // 800 digits
		half + zeros(746) + ".0e-799":               "1",
		"-" + half + zeros(746) + "e-799":           "-1",
		"1" + zeros(799) + ".0E-799":                "1",
		"25" + zeros(798) + ".0e-801":               "0.025",
		"1." + half[1:] + zeros(900):                "1", // digits after the point have no limit
		"1." + half[1:] + zeros(900) + "1":          "1.0000000000000002",
		"0." + zeros(850) + "1e+851":                "1",
		"0." + zeros(99_998) + "1e99999":            "1", // five digits of exponent
		"0." + zeros(99_998) + "1E+00000099999":     "1",
		"1e-0000000001":                             "0.1",
		"0.10000000000000000001":                    "0.1", // digits past a float64's own are not kept
		"0e100000":                                  "0",   // zero, whatever its exponent
		"-0.000e-1000000":                           "0",
		"1.7976931348623157e308":                    "1.7976931348623157e+308", // the largest float64
		"5e-324":                                    "5e-324",                  // the smallest but 0
		"2.5e-324":                                  "5e-324",
		"1.0":                                       "1",
		"0.0":                                       "0",
		"1" + zeros(300) + ".5":                     "1e+300",
		"0." + zeros(299) + "1":                     "1e-300",
		"12345678901234567890.5":                    "12345678901234567000",
		"9007199254740993.0":                        "9007199254740992",
		"1e23":                                      "1e+23",
		"-123456789012345678901234567890.125e-0020": "-1234567890.1234567",
	}
}

// tooLong is each number both calls refuse.
func tooLong() []string {
	return []string{
		half + zeros(747) + "e-800", // 801 digits
		"-" + half + zeros(747) + "e-800",
		half + zeros(747) + ".0e-800",
		"1" + zeros(800) + ".0e-800",
		"1" + zeros(800) + ".5",
		"1" + zeros(800) + "E-0",
		"0." + zeros(99_999) + "1e100000", // six digits of exponent
		"1e100000",
		"-1E+100000",
		"1e-100000",
		"0.1e00000100000",
	}
}

// What it costs when this fails: a number handed in as text is taken or refused, or its text is
// written, where the promise says otherwise.
func TestMarshalWritesTheNearestFloat64OrRefusesTheNumber(t *testing.T) {
	t.Parallel()
	for num, text := range read() {
		if nearest(t, num) != nearest(t, text) {
			t.Fatalf("the table gives %s for %s, which is not its nearest float64", text, brief(num))
		}
		for way, v := range raws(num) {
			line, err := jsonl.Marshal(v)
			if want := `{"a":` + text + "}\n"; err != nil || string(line) != want {
				t.Errorf("Marshal of %s as %s = %s, %v; want %s", brief(num), way, brief(string(line)), err, want)
			}
		}
	}
	for _, num := range append(tooLong(),
		"1e400", "-1e400", "1.7976931348623159e308", "1"+zeros(309)+".0",
		"1e-400", "-1e-400", "2e-324", "0."+zeros(400)+"1", "1e-99999",
	) {
		for way, v := range raws(num) {
			line, err := jsonl.Marshal(v)
			if line != nil {
				t.Errorf("Marshal of %s as %s = %s, want no line", brief(num), way, brief(string(line)))
			}
			wantMember(t, err, jsonl.ErrNumber, "a")
			var file bytes.Buffer
			if err := jsonl.NewWriter(&file).Write(v); !errors.Is(err, jsonl.ErrNumber) || file.Len() != 0 {
				t.Errorf("Write of %s as %s = %v and %d bytes written; want ErrNumber and nothing", brief(num), way, err, file.Len())
			}
		}
	}
}

// What it costs when this fails: a number in a file is taken or refused where the promise says
// otherwise, or a refusal does not say which line to look at.
func TestNextReadsTheNearestFloat64OrRefusesTheLine(t *testing.T) {
	t.Parallel()
	for num := range read() {
		got, err := readAll[map[string]float64](`{"a":` + num + "}\n")
		if !errors.Is(err, io.EOF) || len(got) != 1 || got[0]["a"] != nearest(t, num) {
			t.Errorf("a read of %s = %v, %v; want %v", brief(num), got, err, nearest(t, num))
		}
	}
	for _, num := range tooLong() {
		in := "{\"a\":1}\n{\"a\":" + num + "}\n{\"a\":3}\n"
		floats, err := readAll[map[string]float64](in)
		wantLine2(t, err, len(floats), num)
		values, err := readAll[map[string]jsontext.Value](in)
		wantLine2(t, err, len(values), num)
		unread, err := readAll[struct{}](in) // no field takes the number
		wantLine2(t, err, len(unread), num)
		if _, err := readAll[map[string]float64](in, jsonl.Canonical()); !errors.Is(err, jsonl.ErrNotCanonical) || errors.Is(err, jsonl.ErrNumber) {
			t.Errorf("a canonical read of %s = %v, want ErrNotCanonical alone", brief(num), err)
		}
	}
}

// wantLine2 fails the test unless err is ErrNumber of line 2 for the member "a", after one record.
func wantLine2(t *testing.T, err error, records int, num string) {
	t.Helper()
	wantMember(t, err, jsonl.ErrNumber, "a")
	var le *jsonl.LineError
	if !errors.As(err, &le) || le.Line != 2 || records != 1 {
		t.Fatalf("a read of %s = %v after %d records, want a *LineError of line 2 after 1", brief(num), err, records)
	}
}

// What it costs when this fails: a program reads a record, keeps a number of it as raw JSON and
// writes the record again, and the number is taken or refused, or its text is written, where the
// promise says otherwise.
func TestARawNumberReadIsWrittenAsItsNearestFloat64OrRefused(t *testing.T) {
	t.Parallel()
	for num, text := range read() {
		got, err := readAll[map[string]jsontext.Value](`{"a":` + num + "}\n")
		if !errors.Is(err, io.EOF) || len(got) != 1 || string(got[0]["a"]) != num {
			t.Fatalf("a read of %s into a jsontext.Value = %d records, %v; want its text", brief(num), len(got), err)
		}
		line, err := jsonl.Marshal(got[0])
		if want := `{"a":` + text + "}\n"; err != nil || string(line) != want {
			t.Errorf("%s read and written = %s, %v; want %s", brief(num), brief(string(line)), err, want)
		}
	}
	for _, num := range []string{"1e400", "1e-400"} {
		got, err := readAll[map[string]jsontext.Value](`{"a":` + num + "}\n")
		if !errors.Is(err, io.EOF) || len(got) != 1 {
			t.Fatalf("a read of %s into a jsontext.Value = %d records, %v; want 1", num, len(got), err)
		}
		_, err = jsonl.Marshal(got[0])
		wantMember(t, err, jsonl.ErrNumber, "a")
	}
}

// What it costs when this fails: a program tells its user to change a member that is right, or a
// number inside a list or an object is passed over.
func TestARefusedNumbersMemberIsNamed(t *testing.T) {
	t.Parallel()
	long := "1" + zeros(800) + "e-800"
	for _, c := range []struct {
		object        string
		written, read []string
	}{
		{`{"a":[7,[1.5,{"0":[[],{"b":` + long + `}]}]]}`, []string{"a", "0", "b"}, []string{"a", "0", "b"}},
		{`{"a":[1.5,[[2,` + long + `]]]}`, []string{"a"}, []string{"a"}},
		{`{"c":{"b":{"a":` + long + `}},"d":1}`, []string{"c", "b", "a"}, []string{"c", "b", "a"}},
		// Where two are refused, Marshal names the first in the canonical order and Next the line's.
		{`{"z":` + long + `,"b":1e0,"a":{"y":` + long + `}}`, []string{"a", "y"}, []string{"z"}},
		// A string's text is no number, whatever quotes and backslashes it holds.
		{`{"a":"1e100000","b":"\\\"1e100000","c\"1e100000":"\\","d":` + long + `}`, []string{"d"}, []string{"d"}},
	} {
		_, err := jsonl.Marshal(jsontext.Value(c.object))
		wantMember(t, err, jsonl.ErrNumber, c.written...)
		_, err = readAll[map[string]any](c.object + "\n")
		wantMember(t, err, jsonl.ErrNumber, c.read...)
	}
	const text = `{"a":"1e400 \\","b":"\"1e-400","c":"\\\"1e100000"}`
	line, err := jsonl.Marshal(jsontext.Value(text))
	if err != nil || string(line) != text+"\n" {
		t.Fatalf("Marshal of %s = %s, %v; want it as it is", text, line, err)
	}
	if got, err := readAll[map[string]string](text + "\n"); !errors.Is(err, io.EOF) || len(got) != 1 {
		t.Fatalf("a read of %s = %v, %v; want its record", text, got, err)
	}
}

// What it costs when this fails: a program that writes an id as a string on ErrInexactInteger does
// not find that error, or a read refuses an id it holds as text.
func TestAWholeNumberIsNeverErrNumber(t *testing.T) {
	t.Parallel()
	for _, num := range []string{"9007199254740993", "1" + zeros(400), "1" + zeros(799), "1" + zeros(800), "-1" + zeros(800)} {
		for way, v := range raws(num) {
			if _, err := jsonl.Marshal(v); !errors.Is(err, jsonl.ErrInexactInteger) || errors.Is(err, jsonl.ErrNumber) {
				t.Errorf("Marshal of %s as %s = %v, want ErrInexactInteger alone", brief(num), way, err)
			}
		}
		got, err := readAll[map[string]jsontext.Value](`{"a":` + num + "}\n")
		if !errors.Is(err, io.EOF) || len(got) != 1 || string(got[0]["a"]) != num {
			t.Errorf("a read of %s = %d records, %v; want its text", brief(num), len(got), err)
		}
	}
}

// What it costs when this fails: an option a caller hands Marshal decides which number is taken and
// which is refused, where the promise says otherwise.
func TestNoOptionRewritesARawNumberBeforeItIsChecked(t *testing.T) {
	t.Parallel()
	opts := []jsontext.Options{jsontext.CanonicalizeRawInts(true), jsontext.CanonicalizeRawFloats(true)}
	for num, want := range map[string]error{
		"9007199254740993":           jsonl.ErrInexactInteger,
		"1e400":                      jsonl.ErrNumber,
		"1e-400":                     jsonl.ErrNumber,
		half + zeros(747) + "e-800":  jsonl.ErrNumber,
		"0." + zeros(400) + "1e-100": jsonl.ErrNumber,
	} {
		for _, v := range raws(num) {
			_, err := jsonl.Marshal(v, opts...)
			wantMember(t, err, want, "a")
			var file bytes.Buffer
			if err := jsonl.NewWriter(&file, opts...).Write(v); !errors.Is(err, want) || file.Len() != 0 {
				t.Errorf("Write of %s = %v and %d bytes written; want %v and nothing", brief(num), err, file.Len(), want)
			}
		}
	}
}
