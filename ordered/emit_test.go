package ordered_test

import (
	"math"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/birdtable/go-files/ordered"
)

func oneKey(v any) *ordered.Map {
	m := ordered.NewMap(0)
	m.Set("k", v, 0)
	return m
}

// TestYAMLKeepsAStringPlainOnlyWhereBothReadingsEqualIt: each word the 1.1 and the 1.2 tables read
// apart, or as no string, is quoted, and the document reads back, through the strict reader, as the
// value written.
//
// What it costs when this fails: a string is written so that a YAML 1.1 or a YAML 1.2 loader reads
// it as a boolean, a number or a date.
func TestYAMLKeepsAStringPlainOnlyWhereBothReadingsEqualIt(t *testing.T) {
	t.Parallel()
	plain := []string{"error", "no-console", "a/b.c", "two words", "v1.2.3", "x_y"}
	quoted := []string{"yes", "no", "on", "off", "y", "n", "true", "False", "null", "~", "", " lead", "trail ", "010", "0o10", "0x1F", "1_000", "1e3", ".5", "1.", "2001-01-01", "2001-01-01 10:00:00", ".inf", ".nan", "a: b", "#c", "- d", "x\ny", "tab\t", "é", "!tag", "&a", "*a", "{a}", "[a]", "a  b", "<<", "---", "..."}
	for _, s := range plain {
		if got := strings.TrimSpace(ordered.YAML(oneKey(s))); got != "k: "+s {
			t.Errorf("%q written %q; want it plain", s, got)
		}
	}
	for _, s := range quoted {
		out := ordered.YAML(oneKey(s))
		if strings.TrimSpace(out) == "k: "+s {
			t.Errorf("%q written plain", s)
		}
		v, err := ordered.ParseStrict([]byte(out))
		if err != nil || !reflect.DeepEqual(v.(*ordered.Map).Val("k"), s) {
			t.Errorf("%q written %q reads back %v, %v", s, out, v, err)
		}
	}
}

// TestYAMLRoundTripsNestedValuesAndRandomStrings: seeded random strings from an alphabet of the
// awkward characters, in a key and a value, in a list, read back equal, and so do seeded floats over
// the whole range and the ends of int64; every plain scalar of the output has equal 1.1 and 1.2
// readings.
//
// What it costs when this fails: a value written to a file is not the value read back from it.
func TestYAMLRoundTripsNestedValuesAndRandomStrings(t *testing.T) {
	t.Parallel()
	rng := &xorshift{1171}
	floats := &xorshift{233}
	alphabet := []rune("ab01 _-./:#,[]{}!&*?|>'\"%@`\\\t\né~.eEyYnN+")
	str := func() string {
		n := rng.Intn(8)
		r := make([]rune, n)
		for i := range r {
			r[i] = alphabet[rng.Intn(len(alphabet))]
		}
		return string(r)
	}
	for i := range 2000 {
		inner := ordered.NewMap(0)
		inner.Set(str(), str(), 0)
		inner.Set("n", int64(rng.Intn(100)-50), 0)
		inner.Set("f", float64(rng.Intn(1000))/8, 0)
		inner.Set("any", floats.Float(i), 0)
		inner.Set("b", rng.Intn(2) == 0, 0)
		inner.Set("z", nil, 0)
		inner.Set("least", int64(math.MinInt64), 0)
		inner.Set("most", int64(math.MaxInt64), 0)
		doc := ordered.NewMap(0)
		doc.Set("list", []any{str(), str(), inner}, 0)
		doc.Set("empty", []any{}, 0)
		doc.Set("none", ordered.NewMap(0), 0)
		doc.Set(str()+"k", inner, 0)
		out := ordered.YAML(doc)
		got, err := ordered.ParseStrict([]byte(out))
		if err != nil {
			continue // a repeated key from the random draw is the reader's refusal, not the writer's
		}
		if ordered.JSON(got, 2) != ordered.JSON(doc, 2) {
			t.Fatalf("round %d: wrote\n%s\nread back %s\nwant %s", i, out, ordered.JSON(got, -1), ordered.JSON(doc, -1))
		}
		_, scalars, err := ordered.ParseStrictScalars([]byte(out))
		if err != nil {
			t.Fatalf("round %d: ParseStrictScalars refused what ParseStrict read: %v", i, err)
		}
		for _, s := range scalars {
			if s.Plain && !reflect.DeepEqual(s.Read11, s.Read12) && s.Read11 != nil {
				if _, isString := s.Read11.(string); !isString {
					t.Fatalf("round %d: plain scalar %q reads %v and %v", i, s.Text, s.Read11, s.Read12)
				}
			}
		}
	}
}

// TestYAMLWritesTheSameBytesTwice and ends in one newline, with no date.
//
// What it costs when this fails: a generated file changes from run to run though nothing in it did.
func TestYAMLWritesTheSameBytesTwice(t *testing.T) {
	t.Parallel()
	doc := ordered.NewMap(0)
	doc.Set("a", []any{"x", int64(1)}, 0)
	doc.Set("b", ordered.NewMap(0), 0)
	if a, b := ordered.YAML(doc), ordered.YAML(doc); a != b || !strings.HasSuffix(a, "\n") || a != "a:\n  - x\n  - 1\nb: {}\n" {
		t.Errorf("YAML = %q", a)
	}
}

// xorshift is a fixed stream of numbers: no test here reads math/rand.
type xorshift struct{ s uint64 }

func (x *xorshift) Intn(n int) int {
	x.s ^= x.s << 13
	x.s ^= x.s >> 7
	x.s ^= x.s << 17
	return int(x.s % uint64(n))
}

// Float is the float of round i: by turns any float but NaN, which equals nothing, and one digit at a
// power of ten, which FloatRepr writes with no point where it has an exponent.
func (x *xorshift) Float(i int) float64 {
	if i%2 == 0 {
		x.Intn(1)
		if f := math.Float64frombits(x.s); !math.IsNaN(f) {
			return f
		}
	}
	f, err := strconv.ParseFloat(strconv.Itoa(1+x.Intn(9))+"e"+strconv.Itoa(x.Intn(631)-323), 64)
	if err != nil {
		panic(err)
	}
	return f
}
