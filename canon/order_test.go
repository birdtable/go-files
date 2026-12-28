package canon_test

import (
	"cmp"
	"slices"
	"testing"

	"github.com/birdtable/go-files/canon"
)

// What it costs when this fails: a program that ranges over a map by SortedKeys prints it in another
// order than the encoder writes it in, or in no settled order.
func TestSortedKeysAreInUTF16Order(t *testing.T) {
	t.Parallel()
	emoji, dalet := string(rune(0x1f600)), string(rune(0xfb33))
	m := map[string]int{"b": 2, "a": 1, dalet: 6, "é": 4, "B": 3, "-": 0, emoji: 5}
	got := canon.SortedKeys(m)
	want := []string{"-", "B", "a", "b", "é", emoji, dalet}
	if !slices.Equal(got, want) {
		t.Errorf("SortedKeys = %q, want %q", got, want)
	}
	if got := canon.SortedKeys(map[string]int(nil)); got == nil || len(got) != 0 {
		t.Errorf("SortedKeys(nil) = %#v, want an empty slice", got)
	}
}

// What it costs when this fails: keys past U+FFFF are sorted by their bytes, and the document's bytes
// part from every other implementation of the RFC.
func TestCompareOrdersByUTF16CodeUnits(t *testing.T) {
	t.Parallel()
	emoji, dalet, private := string(rune(0x1f600)), string(rune(0xfb33)), string(rune(0xe000))
	tests := []struct {
		name string
		a, b string
		want int
	}{
		{"the empty string first", "", "a", -1},
		{"a shorter start first", "a", "aa", -1},
		{"by the first unit that differs", "ab", "aa", 1},
		{"one string is itself", "é" + emoji, "é" + emoji, 0},
		{"below U+10000 by code point", "ö", "€", -1},
		{"above U+FFFF before U+FB33, as its first unit is a surrogate", emoji, dalet, -1},
		{"above U+FFFF before U+E000", private, emoji, 1},
		{"above U+FFFF after U+D7FF", string(rune(0xd7ff)), emoji, -1},
		{"two above U+FFFF by code point", string(rune(0x1f601)), emoji, 1},
		{"two above U+FFFF with other first units", string(rune(0x10000)), string(rune(0x10400)), -1},
		{"bytes that are not UTF-8 are never equal to other bytes", "\xff", "\xfe", 1},
		{"bad bytes and the replacement character are two strings", "\xff", "�", 1},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := canon.Compare(tc.a, tc.b); got != tc.want {
				t.Errorf("Compare(%q, %q) = %d, want %d", tc.a, tc.b, got, tc.want)
			}
			if got := canon.Compare(tc.b, tc.a); got != -tc.want {
				t.Errorf("Compare(%q, %q) = %d, want %d", tc.b, tc.a, got, -tc.want)
			}
		})
	}
}

// TestTheOrderIsTotalOnBytesThatAreNotUTF8: Compare, SortedKeys and SortByID hold strings that are not
// UTF-8 to one order too, and SortByID refuses an id that stands twice among them.
//
// What it costs when this fails: that order is not settled.
func TestTheOrderIsTotalOnBytesThatAreNotUTF8(t *testing.T) {
	t.Parallel()
	a, b, c := "\xef\x80", "\xef\xc3\xa9", "\xef\xbf\xbd"
	want := []string{b, a, c}
	for i, x := range want {
		for j, y := range want {
			if got := canon.Compare(x, y); got != cmp.Compare(i, j) {
				t.Errorf("Compare(%q, %q) = %d, want %d", x, y, got, cmp.Compare(i, j))
			}
		}
	}
	for _, order := range [][]string{{a, b, c}, {a, c, b}, {b, a, c}, {b, c, a}, {c, a, b}, {c, b, a}} {
		for range 20 {
			m := map[string]int{}
			for i, k := range order {
				m[k] = i
			}
			if got := canon.SortedKeys(m); !slices.Equal(got, want) {
				t.Fatalf("SortedKeys of a map built as %q = %q, want %q", order, got, want)
			}
		}
	}
	ids := []string{b, a, c, b}
	refusal(t, canon.SortByID(ids, func(s string) string { return s }), canon.DuplicateID)
	if sorted := []string{b, b, a, c}; !slices.Equal(ids, sorted) {
		t.Errorf("ids after the refusal = %q, want %q", ids, sorted)
	}
}

type entry struct{ id, note string }

// What it costs when this fails: a list a program sorts by id is not in the order it says.
func TestSortByIDSortsByIDInUTF16Order(t *testing.T) {
	t.Parallel()
	s := []entry{{"step.2", "b"}, {"base.1", "a"}, {"step.10", "c"}}
	if err := canon.SortByID(s, func(r entry) string { return r.id }); err != nil {
		t.Fatalf("SortByID: %v", err)
	}
	got := make([]string, 0, len(s))
	for _, r := range s {
		got = append(got, r.id)
	}
	if want := []string{"base.1", "step.10", "step.2"}; !slices.Equal(got, want) {
		t.Errorf("order = %q, want %q", got, want)
	}
}

// What it costs when this fails: two elements with one id stand in the order a map gave them, and the
// bytes of the list change from run to run.
func TestSortByIDRefusesAnIDTwice(t *testing.T) {
	t.Parallel()
	s := []entry{{"b", "1"}, {"a", "2"}, {"b", "3"}}
	err := canon.SortByID(s, func(r entry) string { return r.id })
	ce := refusal(t, err, canon.DuplicateID)
	if ce.Detail != `"b" twice` {
		t.Errorf("detail = %q, want the id named", ce.Detail)
	}
	if s[0].id != "a" {
		t.Errorf("s is not sorted after the refusal: %v", s)
	}
}
