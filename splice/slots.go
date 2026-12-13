package splice

import (
	"bytes"
	"errors"
	"fmt"
	"maps"
	"slices"
)

// The refusals of Slots, each reached through a *SlotError by errors.Is.
var (
	// ErrSlotUnknown is the answer for an end line of a slot that is not open, and for an override
	// whose name no slot of the text has.
	ErrSlotUnknown = errors.New("no open slot has that name")
	// ErrSlotTwice is the answer when a second slot of the text begins with a name already begun.
	ErrSlotTwice = errors.New("a slot name stands twice")
	// ErrSlotUnclosed is the answer when a slot has no end line before the text ends or before
	// another slot begins.
	ErrSlotUnclosed = errors.New("a slot is never ended")
)

// A SlotError is a refusal of Slots: the line of the text it is on, counted from 1, and the slot's
// name. An override whose name the text lacks has a Line of 0.
type SlotError struct {
	Line int
	Name string
	Err  error
}

func (e *SlotError) Error() string {
	if e.Line == 0 {
		return fmt.Sprintf("splice: override %q: %v", e.Name, e.Err)
	}
	return fmt.Sprintf("splice: line %d, slot %q: %v", e.Line, e.Name, e.Err)
}

func (e *SlotError) Unwrap() error { return e.Err }

// A Span is where one slot's lines lie in the answer of Slots: First to Last, counted from 1. A
// slot with no lines has Last one before First. Indent is the leading spaces and tabs of the slot's
// begin line, byte for byte, which the answer no longer holds.
type Span struct {
	Name        string
	First, Last int
	Indent      string
}

// Slots answers text with the slot lines taken out and each slot's lines replaced by its override.
//
// A slot is a begin line, "# slot <name> begin", the lines after it, and an end line,
// "# slot <name> end"; a name has no space or tab. A line is a slot line when it is one once its
// \n, one trailing \r, and its leading and trailing spaces and tabs are taken off. A slot that
// overrides names keeps none of its lines: it holds the override, each line with something besides
// white space written after the begin line's indent, as Splice writes a block, with a \n after a
// last line that has none. A slot overrides does not name keeps its lines as they are. The slot
// lines are not written, and every other byte of text is kept as it is. The spans are each slot's
// lines in the answer and its begin line's indent, in the text's order.
//
// It refuses with a *SlotError naming the line: an end line with no open slot of its name, with
// ErrSlotUnknown; a slot whose name a slot before it has, with ErrSlotTwice; and a slot with no end
// line before the text ends or another slot begins, with ErrSlotUnclosed. It refuses an override
// whose name no slot of the text has with ErrSlotUnknown and Line 0. text is never changed, and it
// reads no file.
func Slots(text []byte, overrides map[string][]byte) ([]byte, []Span, error) {
	out := make([]byte, 0, len(text))
	var spans []Span
	seen := map[string]bool{}
	open, openLine, bodyAt, lines := "", 0, 0, 0 // lines counts the answer's \n
	var indent []byte
	for at, n := 0, 1; at < len(text); n++ {
		next := len(text)
		if i := bytes.IndexByte(text[at:], '\n'); i >= 0 {
			next = at + i + 1
		}
		name, kind, lead := slotLine(text[at:next])
		switch {
		case kind == "begin" && open != "":
			return nil, nil, &SlotError{Line: openLine, Name: open, Err: ErrSlotUnclosed}
		case kind == "begin" && seen[name]:
			return nil, nil, &SlotError{Line: n, Name: name, Err: ErrSlotTwice}
		case kind == "begin":
			seen[name], open, openLine, bodyAt, indent = true, name, n, next, lead
		case kind == "end" && name != open:
			return nil, nil, &SlotError{Line: n, Name: name, Err: ErrSlotUnknown}
		case kind == "end":
			first, mark := lines+1, len(out)
			if block, ok := overrides[name]; ok {
				out = indented(out, block, indent)
			} else {
				out = append(out, text[bodyAt:at]...)
			}
			lines += bytes.Count(out[mark:], []byte("\n"))
			spans = append(spans, Span{Name: name, First: first, Last: lines, Indent: string(indent)})
			open = ""
		case open == "":
			out = append(out, text[at:next]...)
			if text[next-1] == '\n' {
				lines++
			}
		}
		at = next
	}
	if open != "" {
		return nil, nil, &SlotError{Line: openLine, Name: open, Err: ErrSlotUnclosed}
	}
	for _, name := range slices.Sorted(maps.Keys(overrides)) {
		if !seen[name] {
			return nil, nil, &SlotError{Name: name, Err: ErrSlotUnknown}
		}
	}
	return out, spans, nil
}

// slotLine answers a slot line's name, its kind, begin or end, and its indent; kind is "" for a
// line that is not one.
func slotLine(line []byte) (name, kind string, lead []byte) {
	core, lead := marker(line)
	rest, ok := bytes.CutPrefix(bytes.TrimRight(core, " \t"), []byte("# slot "))
	if !ok {
		return "", "", nil
	}
	for _, k := range []string{"begin", "end"} {
		if n, ok := bytes.CutSuffix(rest, []byte(" "+k)); ok && len(n) > 0 && !bytes.ContainsAny(n, " \t") {
			return string(n), k, lead
		}
	}
	return "", "", nil
}
