package canon_test

import (
	"errors"
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/birdtable/go-files/canon"
)

// golden is a value with its Document and Canonical encodings, each a literal.
// Line is the canonical bytes and an LF.
type golden struct {
	name      string
	v         canon.Value
	document  string
	canonical string
}

func goldens() []golden {
	return []golden{
		{
			name: "empty object", v: canon.Object{},
			document: "{}\n", canonical: "{}",
		},
		{
			name: "nil array", v: canon.Array(nil),
			document: "[]\n", canonical: "[]",
		},
		{
			name:      "empty containers inside",
			v:         canon.Object{"c": canon.Array{canon.Object(nil)}, "a": canon.Array{}, "b": canon.Object{}},
			document:  "{\n  \"a\": [],\n  \"b\": {},\n  \"c\": [\n    {}\n  ]\n}\n",
			canonical: "{\"a\":[],\"b\":{},\"c\":[{}]}",
		},
		{
			// A whole Float is written as its Int is, and negative zero as 0.
			name: "whole numbers to 2^53 - 1",
			v: canon.Array{
				canon.Int(canon.MaxSafe), canon.Int(-canon.MaxSafe), canon.Int(0),
				canon.Float(1), canon.Float(math.Copysign(0, -1)), canon.Float(1e2),
			},
			document:  "[\n  9007199254740991,\n  -9007199254740991,\n  0,\n  1,\n  0,\n  100\n]\n",
			canonical: "[9007199254740991,-9007199254740991,0,1,0,100]",
		},
		{
			// Every sample of RFC 8785 Appendix B within MaxSafe, by its bits,
			// with the RFC's text for it.
			name: "float forms of RFC 8785 Appendix B",
			v: canon.Array{
				canon.Float(0.5), canon.Float(-2.5),
				bits(0x0000000000000001), bits(0x8000000000000001),
				bits(0x3eb0c6f7a0b5ed8c), bits(0x3eb0c6f7a0b5ed8d), canon.Float(1.5e-7),
				bits(0x41b3de4355555553), bits(0x41b3de4355555554), bits(0x41b3de4355555555),
				bits(0x41b3de4355555556), bits(0x41b3de4355555557),
				bits(0xbecbf647612f3696), bits(0x43143ff3c1cb0959),
			},
			document: "[\n  0.5,\n  -2.5,\n  5e-324,\n  -5e-324,\n  9.999999999999997e-7,\n  0.000001,\n  1.5e-7,\n" +
				"  333333333.3333332,\n  333333333.33333325,\n  333333333.3333333,\n  333333333.3333334,\n" +
				"  333333333.33333343,\n  -0.0000033333333333333333,\n  1424953923781206.2\n]\n",
			canonical: "[0.5,-2.5,5e-324,-5e-324,9.999999999999997e-7,0.000001,1.5e-7,333333333.3333332," +
				"333333333.33333325,333333333.3333333,333333333.3333334,333333333.33333343," +
				"-0.0000033333333333333333,1424953923781206.2]",
		},
		{
			// RFC 8785 section 3.2.3's sorting test: U+1F600 sorts before
			// U+FB33 by its UTF-16 code units, where byte order would put it
			// after.
			name: "keys in UTF-16 order, RFC 8785 section 3.2.3",
			v: canon.Object{
				"\u20ac": canon.String("Euro Sign"), "\r": canon.String("Carriage Return"),
				"\ufb33": canon.String("Hebrew Letter Dalet With Dagesh"), "1": canon.String("One"),
				"\U0001f600": canon.String("Emoji: Grinning Face"), "\u0080": canon.String("Control"),
				"\u00f6": canon.String("Latin Small Letter O With Diaeresis"),
			},
			document: "{\n  \"\\r\": \"Carriage Return\",\n  \"1\": \"One\",\n  \"\u0080\": \"Control\",\n" +
				"  \"ö\": \"Latin Small Letter O With Diaeresis\",\n  \"€\": \"Euro Sign\",\n" +
				"  \"\U0001f600\": \"Emoji: Grinning Face\",\n  \"\ufb33\": \"Hebrew Letter Dalet With Dagesh\"\n}\n",
			canonical: "{\"\\r\":\"Carriage Return\",\"1\":\"One\",\"\u0080\":\"Control\"," +
				"\"ö\":\"Latin Small Letter O With Diaeresis\",\"€\":\"Euro Sign\"," +
				"\"\U0001f600\":\"Emoji: Grinning Face\",\"\ufb33\":\"Hebrew Letter Dalet With Dagesh\"}",
		},
		{
			// The short escapes, \u00xx for the other controls, and nothing
			// else escaped: not DEL, the slash, U+2028 or the HTML characters.
			name:      "escapes",
			v:         canon.String("q\" b\\ n\n t\t r\r bs\b ff\f c\x01 us\x1f del\x7f / \u2028 <>&"),
			document:  "\"q\\\" b\\\\ n\\n t\\t r\\r bs\\b ff\\f c\\u0001 us\\u001f del\x7f / \u2028 <>&\"\n",
			canonical: "\"q\\\" b\\\\ n\\n t\\t r\\r bs\\b ff\\f c\\u0001 us\\u001f del\x7f / \u2028 <>&\"",
		},
		{
			name: "composed accent", v: canon.String("\u00e9"),
			document: "\"\u00e9\"\n", canonical: "\"\u00e9\"",
		},
		{
			name: "decomposed accent, not normalised", v: canon.String("e\u0301"),
			document: "\"e\u0301\"\n", canonical: "\"e\u0301\"",
		},
		{
			name: "a document",
			v: canon.Object{
				"b": canon.Int(1),
				"a": canon.Object{"d": canon.Bool(true), "c": canon.Null{}},
				"A": canon.Array{canon.String("x"), canon.Bool(false)},
			},
			document:  "{\n  \"A\": [\n    \"x\",\n    false\n  ],\n  \"a\": {\n    \"c\": null,\n    \"d\": true\n  },\n  \"b\": 1\n}\n",
			canonical: "{\"A\":[\"x\",false],\"a\":{\"c\":null,\"d\":true},\"b\":1}",
		},
		{
			// RFC 8785 section 3.2.2's sample, whose bytes section 3.2.4 gives,
			// less its 1e+30: a whole number past 2^53 - 1, which canon refuses.
			name: "the sample of RFC 8785 section 3.2.2, less 1e+30",
			v: canon.Object{
				"numbers": canon.Array{
					canon.Float(333333333.33333329), canon.Float(4.50), canon.Float(2e-3),
					canon.Float(0.000000000000000000000000001),
				},
				"string":   canon.String("\u20ac$\u000F\u000aA'\u0042\u0022\u005c\\\"/"),
				"literals": canon.Array{canon.Null{}, canon.Bool(true), canon.Bool(false)},
			},
			document: "{\n  \"literals\": [\n    null,\n    true,\n    false\n  ],\n  \"numbers\": [\n" +
				"    333333333.3333333,\n    4.5,\n    0.002,\n    1e-27\n  ],\n" +
				"  \"string\": \"€$\\u000f\\nA'B\\\"\\\\\\\\\\\"/\"\n}\n",
			canonical: "{\"literals\":[null,true,false],\"numbers\":[333333333.3333333,4.5,0.002,1e-27]," +
				"\"string\":\"€$\\u000f\\nA'B\\\"\\\\\\\\\\\"/\"}",
		},
		{
			name: "empty string", v: canon.String(""),
			document: "\"\"\n", canonical: "\"\"",
		},
		{
			name: "null", v: canon.Null{},
			document: "null\n", canonical: "null",
		},
	}
}

// bits is the Float with the IEEE 754 bits b, as RFC 8785 Appendix B names
// its samples.
func bits(b uint64) canon.Float { return canon.Float(math.Float64frombits(b)) }

// What it costs when this fails: a later version writes a value in other bytes than the last did, and
// every signature and hash a program kept over the old bytes stops matching.
func TestTheGoldenValuesEncodeToTheirLiteralBytes(t *testing.T) {
	t.Parallel()
	gs := goldens()
	if len(gs) == 0 {
		t.Fatal("no goldens")
	}
	for _, g := range gs {
		t.Run(g.name, func(t *testing.T) {
			t.Parallel()
			for _, c := range []struct {
				layout canon.Layout
				want   string
			}{{canon.Document, g.document}, {canon.Line, g.canonical + "\n"}, {canon.Canonical, g.canonical}} {
				got, err := canon.Encode(g.v, c.layout)
				if err != nil {
					t.Fatalf("Encode(layout %d): %v", c.layout, err)
				}
				if string(got) != c.want {
					t.Errorf("Encode(layout %d)\n got %q\nwant %q", c.layout, got, c.want)
				}
			}
		})
	}
}

// What it costs when this fails: two names a file system or another reader tells apart become one
// here, and a document changes under its reader's hands.
func TestAComposedAndADecomposedAccentHaveTwoEncodings(t *testing.T) {
	t.Parallel()
	a, errA := canon.Encode(canon.String("é"), canon.Canonical)
	b, errB := canon.Encode(canon.String("é"), canon.Canonical)
	if errA != nil || errB != nil {
		t.Fatalf("Encode: %v, %v", errA, errB)
	}
	if string(a) == string(b) {
		t.Errorf("both are written %s; canon must not normalise Unicode", a)
	}
}

// refusal asserts err is a canon refusal of kind k.
func refusal(t *testing.T, err error, k canon.Kind) *canon.Error {
	t.Helper()
	var ce *canon.Error
	if !errors.As(err, &ce) {
		t.Fatalf("err = %v, want a *canon.Error of kind %q", err, k)
	}
	if ce.Kind != k {
		t.Fatalf("kind = %q (%v), want %q", ce.Kind, err, k)
	}
	return ce
}

// embedded implements canon.Value by embedding a canon type, from outside
// the package.
type embedded struct {
	canon.Null
	secret string
}

// nested is depth arrays, one inside the next, around null.
func nested(depth int) canon.Value {
	var v canon.Value = canon.Null{}
	for range depth {
		v = canon.Array{v}
	}
	return v
}

// What it costs when this fails: a program signs a document that another reader reads as another value,
// a whole number rounded among them, or a value that holds itself takes the process down.
func TestTheEncoderRefusesWhatHasNoCanonicalForm(t *testing.T) {
	t.Parallel()
	selfArray := canon.Array{nil}
	selfArray[0] = selfArray
	selfObject := canon.Object{}
	selfObject["me"] = selfObject
	one := canon.Int(1)
	tests := []struct {
		name string
		v    canon.Value
		kind canon.Kind
		path string
	}{
		{"a nil value at the top", nil, canon.NilValue, ""},
		{"a nil value in an array", canon.Array{canon.Int(1), nil}, canon.NilValue, "/1"},
		{"a nil value in an object", canon.Object{"a/b~": nil}, canon.NilValue, "/a~1b~0"},
		{"a string that is not UTF-8", canon.Object{"k": canon.String("\xff")}, canon.BadUTF8, "/k"},
		{"a key that is not UTF-8", canon.Object{"\xc0\x80": canon.Null{}}, canon.BadUTF8, ""},
		{"NaN", canon.Array{canon.Float(math.NaN())}, canon.NotFinite, "/0"},
		{"plus infinity", canon.Float(math.Inf(1)), canon.NotFinite, ""},
		{"minus infinity", canon.Float(math.Inf(-1)), canon.NotFinite, ""},
		{"an Int one past 2^53 - 1", canon.Object{"n": canon.Int(canon.MaxSafe + 1)}, canon.TooLarge, "/n"},
		{"an Int one below -(2^53 - 1)", canon.Int(-canon.MaxSafe - 1), canon.TooLarge, ""},
		{"the largest Int", canon.Int(math.MaxInt64), canon.TooLarge, ""},
		{"the smallest Int", canon.Int(math.MinInt64), canon.TooLarge, ""},
		{"a Float of 2^53", canon.Float(1 << 53), canon.TooLarge, ""},
		{"a Float of -2^53", canon.Float(-(1 << 53)), canon.TooLarge, ""},
		{"the 1e+30 of RFC 8785's sample", canon.Array{canon.Float(4.5), canon.Float(1e30)}, canon.TooLarge, "/1"},
		{"the largest Float", canon.Float(math.MaxFloat64), canon.TooLarge, ""},
		{"one level past MaxDepth", nested(canon.MaxDepth + 1), canon.TooDeep, ""},
		{"an array that holds itself", selfArray, canon.TooDeep, ""},
		{"an object that holds itself", selfObject, canon.TooDeep, ""},
		{"a type that embeds a canon type", canon.Array{embedded{secret: "x"}}, canon.Misuse, "/0"},
		{"a pointer to a canon type", canon.Array{&one}, canon.Misuse, "/0"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, err := canon.Encode(tc.v, canon.Document)
			if got != nil {
				t.Errorf("Encode returned %d bytes with its refusal", len(got))
			}
			ce := refusal(t, err, tc.kind)
			if tc.kind != canon.TooDeep && ce.Path != tc.path {
				t.Errorf("path = %q, want %q", ce.Path, tc.path)
			}
			if ce.Offset != -1 {
				t.Errorf("offset = %d, want -1 for an encoder refusal", ce.Offset)
			}
		})
	}
}

// What it costs when this fails: a value Decode takes is one the encoder refuses.
func TestAValueAtMaxDepthIsEncoded(t *testing.T) {
	t.Parallel()
	got, err := canon.Encode(nested(canon.MaxDepth), canon.Line)
	if err != nil {
		t.Fatalf("Encode at MaxDepth: %v", err)
	}
	if len(got) != 2*canon.MaxDepth+len("null\n") {
		t.Errorf("len = %d", len(got))
	}
}

// What it costs when this fails: a layout that is none of the three is written as one of them, and the
// caller hashes bytes it did not ask for.
func TestAnUnknownLayoutIsRefused(t *testing.T) {
	t.Parallel()
	_, err := canon.Encode(canon.Null{}, canon.Layout(7))
	refusal(t, err, canon.Misuse)
}

// What it costs when this fails: a person is told a document is refused and not where to look in it.
func TestTheErrorSaysItsKindAndWhere(t *testing.T) {
	t.Parallel()
	_, encErr := canon.Encode(canon.Array{nil}, canon.Line)
	_, decErr := canon.Decode([]byte(`{"a":1,"a":2}`))
	_, markErr := canon.Decode([]byte("\xef\xbb\xbf{}"))
	_, plusErr := canon.Decode([]byte("+1"))
	for _, c := range []struct {
		err  error
		want string
	}{
		{encErr, `canon: nil value at "/0": a nil Value: write Null{} for null, or leave the member out`},
		{decErr, `canon: duplicate key at byte 7: "a" twice`},
		{markErr, `canon: bad syntax at byte 0: a value cannot start with the byte 0xef`},
		{plusErr, `canon: bad syntax at byte 0: a value cannot start with '+'`},
	} {
		if c.err == nil {
			t.Errorf("no refusal, want %q", c.want)
		} else if c.err.Error() != c.want {
			t.Errorf("Error() = %q, want %q", c.err.Error(), c.want)
		}
	}
}

// TestARefusalQuotesAtMost64Bytes: a Detail quotes at most 64 bytes of a key, an id, a string or a
// number, cut between two characters, and "..." stands for the rest.
//
// What it costs when this fails: a Detail quotes more than that, or a part of a character.
func TestARefusalQuotesAtMost64Bytes(t *testing.T) {
	t.Parallel()
	a := func(n int) string { return strings.Repeat("a", n) }
	decode := func(s string) error {
		if _, err := canon.Decode([]byte(s)); err != nil {
			return fmt.Errorf("decode: %w", err)
		}
		return nil
	}
	twice := func(k string) error { return decode(`{"` + k + `":1,"` + k + `":2}`) }
	ids := []string{a(63) + "é", a(63) + "é"}
	_, encErr := canon.Encode(canon.String(a(70)+"\xff"), canon.Line)
	_, strayErr := canon.Encode(canon.String(a(59)+"\U0001f600\x80\x80"), canon.Line)
	for _, c := range []struct {
		name string
		err  error
		want string
	}{
		{"a key of 64 bytes is whole", twice(a(64)), `"` + a(64) + `" twice`},
		{"a key of 65 bytes is cut", twice(a(65)), `"` + a(64) + `"... twice`},
		{"a key with a character of four bytes across the cut", twice(a(61) + "\U0001f600"), `"` + a(61) + `"... twice`},
		{"an id with a character of two bytes across the cut", canon.SortByID(ids, func(s string) string { return s }), `"` + a(63) + `"... twice`},
		{"a number too large", decode("9" + strings.Repeat("0", 99)), "9" + strings.Repeat("0", 63) + "... is past 2^53 - 1, so a reader would round it"},
		{"a number with a long exponent", decode("1e" + strings.Repeat("9", 99)), "1e" + strings.Repeat("9", 62) + "... has an exponent of more than 5 digits"},
		{"a number with 801 digits before its point", decode("1" + strings.Repeat("0", 800) + "e-800"), "1" + strings.Repeat("0", 63) + "... has more than 800 digits before its point"},
		{"a string the encoder refuses", encErr, `a string "` + a(64) + `"...`},
		{"a string with a whole character and bytes of none at the cut", strayErr, `a string "` + a(59) + `\U0001f600\x80"...`},
	} {
		ce, ok := errors.AsType[*canon.Error](c.err)
		if !ok {
			t.Errorf("%s: err = %v, want a *canon.Error", c.name, c.err)
		} else if ce.Detail != c.want {
			t.Errorf("%s: detail = %q, want %q", c.name, ce.Detail, c.want)
		}
	}
}

// What it costs when this fails: a refusal prints a number, or the word of another refusal.
func TestEveryKindHasAWord(t *testing.T) {
	t.Parallel()
	kinds := []canon.Kind{
		canon.BadSyntax, canon.BadUTF8, canon.DuplicateKey, canon.TooLarge, canon.NotFinite,
		canon.Underflow, canon.TooDeep, canon.NilValue, canon.Misuse, canon.DuplicateID,
	}
	seen := map[string]bool{}
	for _, k := range kinds {
		w := k.String()
		if w == "" || seen[w] {
			t.Errorf("kind %d has the word %q, empty or taken", int(k), w)
		}
		seen[w] = true
	}
	if len(seen) != 10 {
		t.Fatalf("%d words, want 10", len(seen))
	}
	if got := canon.Kind(0).String(); got != "kind 0" {
		t.Errorf("Kind(0) = %q, want kind 0", got)
	}
}
