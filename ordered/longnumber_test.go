package ordered_test

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"testing"

	"github.com/birdtable/go-files/ordered"
)

// nearOne is the 54 digits of 1 + 2^-53, written without their point. With its point after the 1 it
// lies halfway between 1 and the next float64, and the even one of the two is 1.
const nearOne = "100000000000000011102230246251565404236316680908203125"

// zeros is n zeros in a row.
func zeros(n int) string { return strings.Repeat("0", n) }

type (
	refused string   // a refusal of a number of this kind, float or integer
	text    struct{} // the scalar read as its text
)

// TestALongNumberIsReadUpToItsLimitsAndRefusedPastThem: every reader reads a number in range with
// 800 digits before its point, or five in its exponent, as the float64 nearest to it, and refuses one
// with more, with its line. The value of each row is worked out with whole numbers alone.
//
// What it costs when this fails: a number past a limit is read, or one within them is refused.
func TestALongNumberIsReadUpToItsLimitsAndRefusedPastThem(t *testing.T) {
	t.Parallel()
	by11 := map[string]func([]byte) (any, error){
		"ParseStrict": ordered.ParseStrict,
		"ParseStrictScalars": func(data []byte) (any, error) {
			v, _, err := ordered.ParseStrictScalars(data)
			if err != nil {
				return nil, fmt.Errorf("read: %w", err)
			}
			return v, nil
		},
		"ParseAliased":         ordered.ParseAliased,
		"ParseAliasedTextKeys": ordered.ParseAliasedTextKeys,
		"ParseYAML":            ordered.ParseYAML,
		"ParseTextKeys":        ordered.ParseTextKeys,
	}
	for _, c := range []struct {
		name, text string
		r12, r11   any
	}{
		{"800 digits, exponent, no point", nearOne + zeros(746) + "e-799", 1.0, text{}},
		{"801 digits, exponent, no point", nearOne + zeros(747) + "e-800", refused("float"), text{}},
		{"800 digits, point, exponent", nearOne + zeros(746) + ".0e-799", 1.0, 1.0},
		{"801 digits, point, exponent", nearOne + zeros(747) + ".0e-800", refused("float"), refused("float")},
		{"minus, 800 digits", "-" + nearOne + zeros(746) + ".0e-799", -1.0, -1.0},
		{"minus, 801 digits", "-" + nearOne + zeros(747) + ".0e-800", refused("float"), refused("float")},
		{"plus, 800 digits", "+" + nearOne + zeros(746) + ".0e-799", 1.0, 1.0},
		{"plus, 801 digits", "+" + nearOne + zeros(747) + ".0e-800", refused("float"), refused("float")},
		{"10^15 in 800 digits", "10000000000000000625" + zeros(780) + ".0e-784", 1000000000000000.0, 1000000000000000.0},
		{"10^15 in 801 digits", "10000000000000000625" + zeros(781) + ".0e-785", refused("float"), refused("float")},
		{"past 2^53 - 1 in 800 digits", "9007199254740993" + zeros(783) + "1.0e-784", 9007199254740994.0, 9007199254740994.0},
		{"past 2^53 - 1 in 801 digits", "9007199254740993" + zeros(784) + "1.0e-785", refused("float"), refused("float")},
		{"a small value in 800 digits", "25" + zeros(798) + ".0e-801", 0.025, 0.025},
		{"a small value in 801 digits", "25" + zeros(799) + ".0e-802", refused("float"), refused("float")},
		{"a one and zeros, 800 digits", "1" + zeros(799) + ".0e-799", 1.0, 1.0},
		{"a one and zeros, 801 digits", "1" + zeros(800) + ".0e-800", refused("float"), refused("float")},
		{"800 digits alone", "1" + zeros(799), refused("float"), refused("integer")},
		{"801 digits alone", "1" + zeros(800), refused("float"), refused("integer")},
		{"801 digits and a point", "1" + zeros(800) + ".5", refused("float"), refused("float")},
		{"954 digits after the point", "1.00000000000000011102230246251565404236316680908203125" + zeros(900) + "1", 1.0000000000000002, 1.0000000000000002},
		{"850 zeros after the point", "0." + zeros(850) + "1e+851", 1.0, 1.0},
		{"5 leading zeros, then 800 digits", zeros(5) + nearOne + zeros(746) + ".0e-799", 1.0, 1.0},
		{"5 leading zeros, then 801 digits", zeros(5) + nearOne + zeros(747) + ".0e-800", refused("float"), refused("float")},
		{"801 leading zeros, then 1.5", zeros(801) + "1.5", 1.5, 1.5},
		{"801 zeros before the point", zeros(801) + ".0e+5", 0.0, 0.0},
		{"an underscore in 800 digits", "1_" + nearOne[1:] + zeros(746) + ".0e-799", text{}, 1.0},
		{"an underscore in 801 digits", "1_" + nearOne[1:] + zeros(747) + ".0e-800", text{}, refused("float")},
		{"exponent of 6 digits, plus", "1.0e+100000", refused("float"), refused("float")},
		{"exponent of 6 digits, minus", "1.0e-100000", 0.0, 0.0},
		{"exponent of 6 digits on zero", "0.0e+100000", 0.0, 0.0},
		{"exponent with leading zeros", "1.0e+000001", 10.0, 10.0},
		{"exponent of 5 digits, zeros after the point", "0." + zeros(99998) + "1e+99999", 1.0, 1.0},
		{"exponent of 6 digits, zeros after the point", "0." + zeros(99999) + "1e+100000", refused("float"), refused("float")},
		{"too small, 800 digits", "1" + zeros(799) + ".0e-2000", 0.0, 0.0},
		{"too small, 801 digits", "1" + zeros(800) + ".0e-2000", refused("float"), refused("float")},
		{"a capital E, 801 digits", "10000000000000000625" + zeros(781) + "E-785", refused("float"), text{}},
		{"exponent of 6 digits, no sign", "1.0e100000", refused("float"), text{}},
		{"no digit before the point, exponent of 6 digits", "." + zeros(99999) + "1e+100000", refused("float"), refused("float")},
		{"both rules, plus", nearOne + zeros(747) + ".0e+100000", refused("float"), refused("float")},
		{"both rules, minus", nearOne + zeros(747) + ".0e-100000", refused("float"), refused("float")},
		{"hex, 801 digits", "0x" + strings.Repeat("f", 801), refused("float"), refused("integer")},
		{"hex, 801 leading zeros", "0x" + zeros(801) + "ff", int64(255), int64(255)},
		{"octal of YAML 1.2, 801 digits", "0o" + strings.Repeat("7", 801), refused("float"), text{}},
		{"octal of YAML 1.1, 801 digits", "0" + strings.Repeat("7", 801), refused("float"), refused("integer")},
		{"base 60, 801 digits in its first part", "1" + zeros(800) + ":30.5", text{}, refused("float")},
		{"800 digits, and 800 after the point", nearOne + zeros(746) + "." + zeros(799) + "1e-799", 1.0000000000000002, 1.0000000000000002},
		{"minus, exponent of 6 digits", "-1.0E+100000", refused("float"), refused("float")},
	} {
		longNumberReads(t, "ParseStrict12 of "+c.name, ordered.ParseStrict12, c.text, c.r12)
		for name, read := range by11 {
			longNumberReads(t, name+" of "+c.name, read, c.text, c.r11)
		}
	}
	for name, read := range looseReaders() {
		longNumberReads(t, name+" of 800 digits under a tag", read, "!!float "+nearOne+zeros(746)+".0e-799", 1.0)
		longNumberReads(t, name+" of 801 digits under a tag", read, "!!float "+nearOne+zeros(747)+".0e-800", refused("float"))
	}
}

// longNumberReads holds what read answers for the value s, on line 2, to want.
func longNumberReads(t *testing.T, name string, read func([]byte) (any, error), s string, want any) {
	t.Helper()
	v, err := read([]byte("a: 1\nk: " + s + "\n"))
	if kind, isRefused := want.(refused); isRefused {
		if !errors.Is(err, ordered.ErrSyntax) || !errors.Is(err, strconv.ErrRange) || !strings.Contains(err.Error(), "line 2: "+string(kind)+" ") {
			t.Errorf("%s: %.200v, want the %s at line 2 refused as out of range", name, err, kind)
		}
		return
	}
	if want == (text{}) {
		want = s
	}
	m, isMap := v.(*ordered.Map)
	if err != nil || !isMap {
		t.Errorf("%s: %.200v, want it read", name, err)
		return
	}
	if got := m.Val("k"); got != want {
		t.Errorf("%s: %.200v, want %.200v", name, got, want)
	}
}
