package ordered

import (
	"regexp"
	"testing"
)

// A string that any pattern of the two resolvers matches is not one couldBeTyped turns away. The
// strings are every one of up to three bytes over the bytes the patterns use and a few they do not,
// and the longer words and forms below.
//
// What it costs when this fails: a scalar the patterns type is read as a string, or written without
// quotes and read back as another value.
func TestTheFirstByteCheckRefusesNoTypedScalar(t *testing.T) {
	t.Parallel()
	patterns := []*regexp.Regexp{reNull, reBool, reInt, reFloat, reTime,
		re12Bool, re12Int, re12Oct, re12Hex, re12Float, re12Inf, re12NaN}
	matched := map[*regexp.Regexp]bool{}
	check := func(s string) {
		for _, re := range patterns {
			if re.MatchString(s) {
				matched[re] = true
				if !couldBeTyped(s) {
					t.Fatalf("%q matches %s and is turned away", s, re)
				}
			}
		}
	}
	const alphabet = "~+-._: 0123456789aAbBeEfFiInNoOrRsStTuUxXyYzZlLgq/"
	made := []string{""}
	for range 3 {
		var next []string
		for _, s := range made {
			for _, c := range []byte(alphabet) {
				next = append(next, s+string(c))
				check(s + string(c))
			}
		}
		made = next
	}
	for _, s := range []string{"", "null", "Null", "NULL", "true", "True", "TRUE", ".inf", ".nan", "false", "False", "FALSE", "2026-01-02", "2026-1-2 3:04:05Z", "1:30", "-.inf", ".NaN", "0x1F", "0o17"} {
		check(s)
	}
	for _, re := range patterns {
		if !matched[re] {
			t.Errorf("no string here matches %s, so it is not held", re)
		}
	}
}
