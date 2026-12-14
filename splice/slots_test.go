package splice_test

import (
	"bytes"
	"errors"
	"slices"
	"testing"

	"github.com/birdtable/go-files/splice"
)

// slotBase has two slots, one indented by spaces with \r\n line ends, one by a tab with trailing
// white space on its begin line, and a last line with no \n.
const slotBase = "a: 1\r\n  # slot x begin\r\n  def: 1\r\n  # slot x end\r\nb: 2\n\t# slot y begin \n\tkeep\n\t# slot y end\nlast"

// What it costs when this fails: a project's override is dropped, a default it did not override
// is lost, a slot line is left in the file, or a byte outside the slots changes.
func TestSlotsPutsEachOverrideInItsSlotAndKeepsEveryOtherByte(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		overrides map[string][]byte
		want      string
	}{
		"one named":  {map[string][]byte{"x": []byte("one\n\ntwo")}, "a: 1\r\n  one\n\n  two\nb: 2\n\tkeep\nlast"},
		"none named": {nil, "a: 1\r\n  def: 1\r\nb: 2\n\tkeep\nlast"},
		"emptied":    {map[string][]byte{"y": nil}, "a: 1\r\n  def: 1\r\nb: 2\nlast"},
		"both named": {map[string][]byte{"x": []byte("p\n"), "y": []byte("q\n")}, "a: 1\r\n  p\nb: 2\n\tq\nlast"},
	} {
		got, _, err := splice.Slots([]byte(slotBase), tc.overrides)
		if err != nil || string(got) != tc.want {
			t.Errorf("%s: Slots = %q, %v; want %q", name, got, err, tc.want)
		}
	}
	plain := "# slot a b begin\n# slot begin\n#slot c begin\n"
	if got, spans, err := splice.Slots([]byte(plain), nil); err != nil || string(got) != plain || len(spans) != 0 {
		t.Errorf("Slots of lines that are not slot lines = %q, %v, %v; want them as they are", got, spans, err)
	}
}

// What it costs when this fails: a check that asks whether a line of the file lies in a slot gets
// the wrong slot, or one off by a replaced default, or a caller writes its own lines into a
// slot at another indent than the slot's.
func TestSlotsSpansSayWhereEachSlotsLinesLie(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		overrides map[string][]byte
		want      []splice.Span
	}{
		"three lines": {map[string][]byte{"x": []byte("one\n\ntwo")}, []splice.Span{{Name: "x", First: 2, Last: 4, Indent: "  "}, {Name: "y", First: 6, Last: 6, Indent: "\t"}}},
		"defaults":    {nil, []splice.Span{{Name: "x", First: 2, Last: 2, Indent: "  "}, {Name: "y", First: 4, Last: 4, Indent: "\t"}}},
		"emptied":     {map[string][]byte{"y": nil}, []splice.Span{{Name: "x", First: 2, Last: 2, Indent: "  "}, {Name: "y", First: 4, Last: 3, Indent: "\t"}}},
	} {
		_, spans, err := splice.Slots([]byte(slotBase), tc.overrides)
		if err != nil || !slices.Equal(spans, tc.want) {
			t.Errorf("%s: Slots spans = %v, %v; want %v", name, spans, err, tc.want)
		}
	}
	odd, want := "  # slot x begin\n  d\n# slot x end\n", []splice.Span{{Name: "x", First: 1, Last: 1, Indent: "  "}}
	if got, spans, err := splice.Slots([]byte(odd), map[string][]byte{"x": []byte("p\n")}); err != nil || string(got) != "  p\n" || !slices.Equal(spans, want) {
		t.Errorf("an end line indented otherwise than its begin line: Slots = %q, %v, %v; want %q, %v", got, spans, err, "  p\n", want)
	}
}

// What it costs when this fails: a base and an override that do not fit write a file: an override
// that lands nowhere, a slot that swallows the rest of the base, or two slots of one name.
func TestSlotsRefusesAnUnknownNameATwiceNameAndAnUnclosedSlotNamingTheLine(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		text      string
		overrides map[string][]byte
		line      int
		slot      string
		want      error
	}{
		"override unknown": {"# slot a begin\n# slot a end\n", map[string][]byte{"b": nil, "c": nil}, 0, "b", splice.ErrSlotUnknown},
		"end unbegun":      {"x\n# slot a end\n", nil, 2, "a", splice.ErrSlotUnknown},
		"end of another":   {"# slot a begin\n# slot b end\n# slot a end\n", nil, 2, "b", splice.ErrSlotUnknown},
		"twice":            {"# slot a begin\n# slot a end\n# slot a begin\n# slot a end\n", nil, 3, "a", splice.ErrSlotTwice},
		"never ended":      {"x\n  # slot a begin\r\nrest\n", nil, 2, "a", splice.ErrSlotUnclosed},
		"begun inside":     {"# slot a begin\n# slot b begin\n# slot b end\n# slot a end\n", nil, 1, "a", splice.ErrSlotUnclosed},
	} {
		got, spans, err := splice.Slots([]byte(tc.text), tc.overrides)
		var se *splice.SlotError
		if got != nil || spans != nil || !errors.As(err, &se) || se.Line != tc.line || se.Name != tc.slot || !errors.Is(err, tc.want) {
			t.Errorf("%s: Slots = %q, %v, %v; want nothing and %v on line %d, slot %q", name, got, spans, err, tc.want, tc.line, tc.slot)
		}
	}
}

// What it costs when this fails: the caller's base in memory changes under it, and the next
// project's overrides land in the last one's answer.
func TestSlotsNeverChangesTheTextItIsHanded(t *testing.T) {
	t.Parallel()
	text, block := []byte(slotBase), []byte("one\n")
	keep, keepBlock := bytes.Clone(text), bytes.Clone(block)
	got, _, err := splice.Slots(text, map[string][]byte{"x": block})
	if err != nil {
		t.Fatal(err)
	}
	for i := range got {
		got[i] = 'X'
	}
	if !bytes.Equal(text, keep) || !bytes.Equal(block, keepBlock) {
		t.Errorf("Slots changed the text or the override, or its answer shares memory with them")
	}
}
