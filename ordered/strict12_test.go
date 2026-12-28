package ordered_test

import (
	"errors"
	"math"
	"reflect"
	"strings"
	"testing"

	"github.com/birdtable/go-files/ordered"
)

// What it costs when this fails: a program that reads a file as a YAML 1.2 tool reads it takes off for
// false, or 010 for eight, where that tool does not.
func TestParseStrict12ReadsAPlainScalarByTheCoreSchema(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		in   string
		want any
	}{
		{"off", "off"},
		{"yes", "yes"},
		{"true", true},
		{"FALSE", false},
		{"~", nil},
		{"010", int64(10)},
		{"0o10", int64(8)},
		{"0x1f", int64(31)},
		{"1_000", "1_000"},
		{"1:30", "1:30"},
		{"1e3", float64(1000)},
		{"9223372036854775808", float64(1 << 63)},
		{"0x10000000000000801", float64(18446744073709555712)},
		{"0o2000000000000000004001", float64(18446744073709555712)},
		{"-9223372036854775808", int64(math.MinInt64)},
		{"0x" + strings.Repeat("0", 500) + "10000000000000000", float64(1 << 64)},
		{"1.7976931348623157e308", math.MaxFloat64},
		{".inf", math.Inf(1)},
		{"-.INF", math.Inf(-1)},
		{"2026-01-02", "2026-01-02"},
		{"'12'", "12"},
		{"\"true\"", "true"},
		{"|\n  12\n", "12\n"},
		{"! 12", int64(12)},
		{"! '12'", "12"},
	} {
		v, err := ordered.ParseStrict12([]byte("v: " + tc.in + "\n"))
		if err != nil {
			t.Errorf("%q: %v", tc.in, err)
			continue
		}
		if got := v.(*ordered.Map).Val("v"); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%q = %#v, want %#v", tc.in, got, tc.want)
		}
	}
	if v, err := ordered.ParseStrict12([]byte("off: 1\n")); err != nil || ordered.JSON(v, -1) != `{"off": 1}` {
		t.Errorf("the key off: %v, %v; want it read as text", v, err)
	}
	if v, err := ordered.ParseStrict12(nil); v != nil || err != nil {
		t.Errorf("an empty document: %v, %v; want nil", v, err)
	}
}

// What it costs when this fails: choosing the YAML 1.2 reading drops the refusals of the strict reader.
func TestParseStrict12RefusesTheFormsParseStrictRefuses(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ in, want string }{
		{"a: &x 1\n", "line 1: the anchor &x"},
		{"a:\n  <<: {b: 1}\n", "line 2: merge keys (<<)"},
		{"a: !!str 12\n", "line 1: the tag !!str"},
		{"a: 1\na: 2\n", "line 2: the key a is written again, first at line 1"},
		{"a: 1\n---\nb: 2\n", "expected a single document"},
		{"1e3: x\n", "line 1: a mapping key must be a string, got 1000.0"},
		{"a: 1\nb: 1e999\n", "line 2: float 1e999: value out of range"},
		{"a: -1.5E+999\n", "line 1: float -1.5E+999: value out of range"},
		{"a: 1" + strings.Repeat("0", 309) + "\n", ": value out of range"},
		{"a: 0x" + strings.Repeat("f", 256) + "\n", ": value out of range"},
		{"a: 0o" + strings.Repeat("7", 401) + "\n", ": value out of range"},
	} {
		_, err := ordered.ParseStrict12([]byte(tc.in))
		if !errors.Is(err, ordered.ErrSyntax) || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%q: %v, want a refusal that says %q", tc.in, err, tc.want)
		}
	}
}
