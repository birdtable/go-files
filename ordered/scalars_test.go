package ordered_test

import (
	"errors"
	"fmt"
	"math"
	"reflect"
	"strings"
	"testing"

	"github.com/birdtable/go-files/ordered"
)

// valueOf is the one scalar of a document of a key and its value, the value's.
func valueOf(t *testing.T, doc string) ordered.Scalar {
	t.Helper()
	_, got, err := ordered.ParseStrictScalars([]byte(doc))
	if err != nil || len(got) != 2 || !got[0].Key || got[1].Key {
		t.Fatalf("ParseStrictScalars(%q) = %+v, %v, want a key and a value", doc, got, err)
	}
	return got[1]
}

// TestScalarsGiveBothReadingsOfAPlainScalar: the 1.1 tables and the 1.2 core schema part on each
// row below, and agree on the last ones.
//
// What it costs when this fails: a value two tools read two ways is not seen, or one they agree on
// is said to part.
func TestScalarsGiveBothReadingsOfAPlainScalar(t *testing.T) {
	t.Parallel()
	type refused struct{} // ParseStrict refuses a number int64 or float64 cannot hold: the gate is one.
	for _, c := range []struct {
		name, text string
		r11, r12   any
	}{
		{"yes is a 1.1 boolean and 1.2 text", "yes", true, "yes"},
		{"On is a 1.1 boolean and 1.2 text", "On", true, "On"},
		{"no is a 1.1 boolean and 1.2 text", "no", false, "no"},
		{"a leading zero is 1.1 octal and 1.2 decimal", "010", int64(8), int64(10)},
		{"0o is 1.2 octal and 1.1 text", "0o10", "0o10", int64(8)},
		{"a big 0o is a 1.2 float and 1.1 text", "0o7777777777777777777777", "0o7777777777777777777777", float64(1 << 66)},
		{"an underscore is 1.1 grouping and 1.2 text", "1_000", int64(1000), "1_000"},
		{"0b is 1.1 binary and 1.2 text", "0b11", int64(3), "0b11"},
		{"an exponent with no dot is 1.2 float and 1.1 text", "1e3", "1e3", float64(1000)},
		{"a date is a 1.1 timestamp and 1.2 text", "2026-01-02", ordered.Timestamp("2026-01-02"), "2026-01-02"},
		{"a colon is 1.1 base 60 and 1.2 text", "1:30", int64(90), "1:30"},
		{"hex is the same in both", "0x1F", int64(31), int64(31)},
		{"true is the same in both", "true", true, true},
		{"False is the same in both", "False", false, false},
		{"a decimal is the same in both", "12", int64(12), int64(12)},
		{"a negative decimal is the same in both", "-7", int64(-7), int64(-7)},
		{"a float is the same in both", "1.5", 1.5, 1.5},
		{"inf is the same in both", ".inf", math.Inf(1), math.Inf(1)},
		{"negative inf is the same in both", "-.Inf", math.Inf(-1), math.Inf(-1)},
		{"a tilde is null in both", "~", nil, nil},
		{"null is null in both", "null", nil, nil},
		{"a word is text in both", "text", "text", "text"},
		{"the last base 60 integer int64 holds", "153722867280912930:07", int64(math.MaxInt64), "153722867280912930:07"},
		{"an integer int64 cannot hold is refused by the gate", "9223372036854775808", refused{}, nil},
		{"the first base 60 integer int64 cannot hold is refused too", "153722867280912930:08", refused{}, nil},
		{"a number past float64 is a 1.2 infinity and 1.1 text", "1e999", "1e999", math.Inf(1)},
		{"800 digits and an exponent are a 1.2 float and 1.1 text", nearOne + zeros(746) + "e-799", nearOne + zeros(746) + "e-799", 1.0},
		{"801 digits and an exponent are a 1.2 infinity and 1.1 text", nearOne + zeros(747) + "e-800", nearOne + zeros(747) + "e-800", math.Inf(1)},
		{"801 digits after a minus are the other infinity", "-" + nearOne + zeros(747) + "e-800", "-" + nearOne + zeros(747) + "e-800", math.Inf(-1)},
		{"an exponent of six digits is a 1.2 infinity and 1.1 text", "0." + zeros(99_999) + "1e100000", "0." + zeros(99_999) + "1e100000", math.Inf(1)},
		{"the least int64 is the same in both", "-9223372036854775808", int64(math.MinInt64), int64(math.MinInt64)},
		{"the least int64 in base 60", "-153722867280912930:08", int64(math.MinInt64), "-153722867280912930:08"},
		{"the least int64 in 1.1 hex", "-0x8000000000000000", int64(math.MinInt64), "-0x8000000000000000"},
		{"one below the least int64 is refused", "-9223372036854775809", refused{}, nil},
		{"one below the least int64 in base 60 is refused", "-153722867280912930:09", refused{}, nil},
		{"a base 60 float is 1.1 alone", "1:30.5", 90.5, "1:30.5"},
		{"a float past float64 is refused", "1.0e+999", refused{}, nil},
		{"a base 60 float past float64 is refused too", "1" + strings.Repeat(":0", 174) + ".0", refused{}, nil},
		{"a base 60 integer far past int64 is refused too", "307445734561825861:00", refused{}, nil},
	} {
		doc := "k: " + c.text + "\n"
		if c.r11 == (refused{}) {
			if _, _, err := ordered.ParseStrictScalars([]byte(doc)); !errors.Is(err, ordered.ErrSyntax) {
				t.Errorf("ParseStrictScalars(%q) error = %v, want what ParseStrict says", doc, err)
			}
			continue
		}
		s := valueOf(t, doc)
		if !s.Plain || s.Text != c.text || s.Line != 1 || s.Tag != "" {
			t.Errorf("%s: %+v, want a plain scalar of that text at line 1 with no tag", c.name, s)
		}
		if !reflect.DeepEqual(s.Read11, c.r11) || !reflect.DeepEqual(s.Read12, c.r12) {
			t.Errorf("%s: Read11 %#v, Read12 %#v, want %#v and %#v", c.name, s.Read11, s.Read12, c.r11, c.r12)
		}
	}
}

// TestScalarsReadQuotedAndBlockAsText: only a plain scalar is resolved.
//
// What it costs when this fails: a word quoted so that every loader reads text is said to be read
// two ways.
func TestScalarsReadQuotedAndBlockAsText(t *testing.T) {
	t.Parallel()
	for _, doc := range []string{
		"k: 'yes'\n",
		"k: \"yes\"\n",
		"k: |\n  yes\n",
		"k: >\n  yes\n",
	} {
		got := valueOf(t, doc)
		want := "yes"
		if strings.Contains(doc, "|") || strings.Contains(doc, ">") {
			want = "yes\n"
		}
		if got.Plain || got.Read11 != want || got.Read12 != want || got.Text != want {
			t.Errorf("%q: %+v, want text %q under both readings and not plain", doc, got, want)
		}
	}
}

// TestScalarsComeInDocumentOrderWithTheirLines: keys and values, nested and in a list, each at the
// line it starts on; a key is told from a value.
//
// What it costs when this fails: a message about a scalar names another line, or takes a key for a
// value.
func TestScalarsComeInDocumentOrderWithTheirLines(t *testing.T) {
	t.Parallel()
	_, got, err := ordered.ParseStrictScalars([]byte("a: 1\nb:\n  - x\n  - 0o7: y\n\nc: 'z'\n"))
	if err != nil {
		t.Fatal(err)
	}
	var seen []string
	for _, s := range got {
		kind := "v"
		if s.Key {
			kind = "k"
		}
		seen = append(seen, kind+":"+s.Text+"@"+string(rune('0'+s.Line)))
	}
	want := "k:a@1 v:1@1 k:b@2 v:x@3 k:0o7@4 v:y@4 k:c@6 v:z@6"
	if g := strings.Join(seen, " "); g != want {
		t.Errorf("the scalars are %s, want %s", g, want)
	}
}

// TestScalarsRefuseWhatParseStrictRefuses: one gate, so the error is ParseStrict's, word for word,
// for a tag, an anchor, an alias, a merge key, a repeated key, a key that is not text, a second
// document and a broken one.
//
// What it costs when this fails: a document the strict reader refuses comes through the other door.
func TestScalarsRefuseWhatParseStrictRefuses(t *testing.T) {
	t.Parallel()
	for _, doc := range []string{
		"a: !!str 1\n",
		"a: !x yes\n",
		"a: &x 1\nb: *x\n",
		"a:\n  <<: {b: 1}\n",
		"a: 1\na: 2\n",
		"yes: 1\n",
		"a: 1\n---\nb: 2\n",
		"a: [\n",
	} {
		_, want := ordered.ParseStrict([]byte(doc))
		v, got, err := ordered.ParseStrictScalars([]byte(doc))
		if want == nil {
			t.Fatalf("%q: ParseStrict reads it, the case does not test a refusal", doc)
		}
		if v != nil || got != nil || err == nil || err.Error() != want.Error() || !errors.Is(err, ordered.ErrSyntax) {
			t.Errorf("%q: ParseStrictScalars = %v, %v, %v, want ParseStrict's error %v", doc, v, got, err, want)
		}
	}
}

// TestScalarsFindTheNonSpecificTagTheNodeDrops: a scalar tagged "!" has that tag and its text as its
// YAML 1.2 reading, wherever the two stand, and every other scalar of the document has no tag. A
// value left out has none either, though the parser puts it where the next key's tag is.
//
// What it costs when this fails: a scalar YAML 1.2 reads as text, and this package does not, goes
// unsaid, or one is said that is not there.
func TestScalarsFindTheNonSpecificTagTheNodeDrops(t *testing.T) {
	t.Parallel()
	for doc, want := range map[string]string{
		"! yes\n":                       "yes!",
		"a: ! yes\n":                    "a yes!",
		"a: !   010\n":                  "a 010!",
		"a: !\t010\n":                   "a 010!",
		"a: ! 'b'\n":                    "a b!",
		"a: ! \"b\"\n":                  "a b!",
		"a: ! |\n  b\nc: d\n":           "a b\n! c d",
		"a: !\n  yes\n":                 "a yes!",
		"a: !\n\n  # b\n  yes\n":        "a yes!",
		"a: !\nb: c\n":                  "a ! b c",
		"a: !":                          "a !",
		"! a: b\n":                      "a! b",
		"? ! a\n: ! b\n":                "a! b!",
		"- ! a\n- b\n- ! c\n":           "a! b c!",
		"[! a, b, ! c]\n":               "a! b c!",
		"{! a: b, c: ! d}\n":            "a! b c d!",
		"a: b!\nc: '!'\nd: \"! e\"\n":   "a b! c ! d ! e",
		"? a":                           "a <nil>",
		"? a\n! b: c\n":                 "a <nil> b! c",
		"? a\n? ! b\n":                  "a <nil> b! <nil>",
		"a:\n  ? b\n! c: d\n":           "a b <nil> c! d",
		"a:\n! b: c\n":                  "a <nil> b! c",
		"a:\n  - b\n  -\n! c: d\n":      "a b <nil> c! d",
		"\uFEFFa: ! b\n":                "a b!",
		"é: {ü: ! b}\n":                 "é ü b!",
		"a: b\r! c: d\r":                "a b c! d",
		"a: b\r\n\r\n! c: d\r\n":        "a b c! d",
		"a: b\u0085! c: d\u0085":        "a b c! d",
		"a: b\u2028c:\u2029  ! d\u2028": "a b c d!",
	} {
		_, got, err := ordered.ParseStrictScalars([]byte(doc))
		if err != nil {
			t.Errorf("%q: %v, want it read", doc, err)
			continue
		}
		var said []string
		for _, s := range got {
			word := s.Text + s.Tag
			if s.Tag == "" && s.Text == "" && s.Read12 == nil {
				word = "<nil>"
			}
			said = append(said, word)
			if s.Tag != "" && s.Read12 != s.Text {
				t.Errorf("%q: %+v, want its text as its 1.2 reading", doc, s)
			}
		}
		if have := strings.Join(said, " "); have != want {
			t.Errorf("%q: %q, want %q", doc, have, want)
		}
	}
	// "b!" above is a text as well as a tagged b, so the tag itself is asked for once.
	if s := valueOf(t, "a: b!\n"); s.Tag != "" || s.Text != "b!" {
		t.Errorf("a text that ends in !: %+v, want no tag", s)
	}
	if s := valueOf(t, "a: ! yes\n"); s.Tag != "!" || s.Text != "yes" || s.Read11 != true || s.Read12 != "yes" {
		t.Errorf("a yes tagged !: %+v, want the tag, true by 1.1 and its text by 1.2", s)
	}
}

// TestScalarsOfNothingAreNothing: an empty document, a comment and a null document have no scalar
// to judge.
//
// What it costs when this fails: a caller is handed a scalar no document holds.
func TestScalarsOfNothingAreNothing(t *testing.T) {
	t.Parallel()
	for _, doc := range []string{"", "# only a comment\n", "~\n"} {
		if v, got, err := ordered.ParseStrictScalars([]byte(doc)); err != nil || v != nil || len(got) != 0 {
			t.Errorf("ParseStrictScalars(%q) = %v, %+v, %v, want none", doc, v, got, err)
		}
	}
}

// FuzzParseStrictScalars: ParseStrictScalars refuses what ParseStrict refuses
// with its error, and what it reads it reads to the same value, and whole:
// every scalar has a line, a plain scalar's Read11 is the value ParseStrict
// would give it, and an unplain scalar reads as its text both ways. It runs in CI's daily run; go test runs its seeds.
func FuzzParseStrictScalars(f *testing.F) {
	for _, seed := range []string{
		"k: yes\n",
		"k: 010\nj: 0o10\n",
		"k: 1_000\nj: 0b11\nh: 1e3\n",
		"d: 2026-01-02\nt: 2026-01-02 03:04:05\n",
		"k: 'yes'\nj: \"no\"\nh: |\n  on\n",
		"a: ! yes\n",
		"a: &x 1\nb: *x\n",
		"k: .inf\nj: -.Inf\nh: .NaN\n",
		"k: 9223372036854775808\n",
		"- - - [\n",
		"? [a, b]\n: c\n",
	} {
		f.Add([]byte(seed))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		strict, strictErr := ordered.ParseStrict(data)
		v, got, err := ordered.ParseStrictScalars(data)
		if strictErr != nil {
			if err == nil || err.Error() != strictErr.Error() {
				t.Fatalf("ParseStrict refuses with %v, ParseStrictScalars says %v", strictErr, err)
			}
			return
		}
		if err != nil {
			t.Fatalf("ParseStrictScalars refuses what ParseStrict reads: %v", err)
		}
		if g, w := ordered.JSON(v, -1), ordered.JSON(strict, -1); g != w {
			t.Fatalf("ParseStrictScalars = %s, ParseStrict = %s", g, w)
		}
		for _, s := range got {
			if s.Line < 1 || (s.Tag != "" && s.Tag != "!") {
				t.Fatalf("scalar %+v has no line, or a tag ParseStrict would have refused", s)
			}
			if s.Tag == "!" && s.Read12 != s.Text {
				t.Fatalf("scalar %+v is tagged ! and does not read as its text in 1.2", s)
			}
			if !s.Plain && (s.Read11 != s.Text || s.Read12 != s.Text) {
				t.Fatalf("scalar %+v is not plain and does not read as its text", s)
			}
			switch s.Read12.(type) {
			case nil, bool, int64, float64, string:
			default:
				t.Fatalf("scalar %+v has a 1.2 reading of a type outside nil, bool, int64, float64 and string", s)
			}
		}
	})
}

// TestAnEncodingTheSourceFinderCannotFollowIsRefused: a document in UTF-16 or UTF-32, by its mark or
// by its NUL bytes, one with bytes that are not UTF-8, and one with a byte order mark past its start
// are refused by every reader and LooseSwitches. A mark at the start is read, and is no part of the
// first line.
//
// What it costs when this fails: such a document is read, or one with a mark at its start is refused.
func TestAnEncodingTheSourceFinderCannotFollowIsRefused(t *testing.T) {
	t.Parallel()
	const mark = "\uFEFF"
	wide := func(text string, before, after int) string {
		var b strings.Builder
		for _, c := range []byte(text) {
			b.WriteString(strings.Repeat("\x00", before) + string(rune(c)) + strings.Repeat("\x00", after))
		}
		return b.String()
	}
	readers := map[string]func([]byte) (any, error){
		"ParseStrict":          ordered.ParseStrict,
		"ParseStrict12":        ordered.ParseStrict12,
		"ParseAliased":         ordered.ParseAliased,
		"ParseAliasedTextKeys": ordered.ParseAliasedTextKeys,
		"ParseYAML":            ordered.ParseYAML,
		"ParseTextKeys":        ordered.ParseTextKeys,
		"ParseStrictScalars": func(data []byte) (any, error) {
			v, _, err := ordered.ParseStrictScalars(data)
			if err != nil {
				return nil, fmt.Errorf("read: %w", err)
			}
			return v, nil
		},
		"LooseSwitches": func(data []byte) (any, error) {
			if _, err := ordered.LooseSwitches(data, "a"); err != nil {
				return nil, fmt.Errorf("read: %w", err)
			}
			return nil, nil
		},
	}
	for name, read := range readers {
		for what, doc := range map[string]string{
			"UTF-16, the low byte first":     "\xFF\xFE" + wide("a: b\n", 0, 1),
			"UTF-16, the high byte first":    "\xFE\xFF" + wide("a: b\n", 1, 0),
			"UTF-16 with no mark":            wide("a: b\n", 0, 1),
			"UTF-32, the low byte first":     "\xFF\xFE\x00\x00" + wide("a: b\n", 0, 3),
			"UTF-32, the high byte first":    "\x00\x00\xFE\xFF" + wide("a: b\n", 3, 0),
			"a byte that is no UTF-8":        "a: \xFF\n",
			"a character cut short":          "a: \xE2\x80\n",
			"two marks at the start":         mark + mark + "a: b\n",
			"two marks and then a comment":   mark + mark + "\n#a: b\n",
			"a mark after a line":            "a: b\n" + mark + "c: d\n",
			"a mark at the start and after":  mark + "a: b" + mark + "\n",
			"a mark in quotes":               "a: \"" + mark + "\"\n",
			"a mark after the first element": "a" + mark + ": b\n",
		} {
			if _, err := read([]byte(doc)); !errors.Is(err, ordered.ErrSyntax) {
				t.Errorf("%s of %s: %v, want it refused", name, what, err)
			}
		}
		if _, err := read([]byte(mark + "a: b\n")); err != nil {
			t.Errorf("%s of one mark at the start: %v, want it read", name, err)
		}
	}
	if s := valueOf(t, mark+"a: ! yes\n"); s.Tag != "!" || s.Line != 1 {
		t.Errorf("a tag on a first line after a mark: %+v, want it found on line 1", s)
	}
}
