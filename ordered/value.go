// Package ordered holds a YAML document as values that keep their key order and source lines. It
// reads a document as YAML 1.1 or as YAML 1.2's core schema, loosely or strictly, and writes a
// value as JSON or as YAML with its keys in their order.
//
// It is built on go.yaml.in/yaml/v3, which parses the document into nodes, and adds the values, the
// lines and the refusals. The program chooses the reader. Nothing here limits the bytes the parser is
// given: a program that reads documents it did not write sets that limit itself, before it calls a
// reader.
//
// A value is one of: nil, bool, int64, float64, string, Timestamp, []any or *Map.
//
// # Which reader
//
// ParseStrict is for a document someone else wrote: it refuses each form that makes one place
// stand for another (an anchor, an alias, a merge key), a tag, and a key written twice.
// ParseStrict12 is ParseStrict by YAML 1.2's core schema, and ParseStrictScalars gives each
// scalar's reading by both versions beside the value. ParseAliased and ParseAliasedTextKeys allow
// the anchor and the alias, and hold what they expand to within a budget. ParseYAML and
// ParseTextKeys are the loose readers. Each refusal is a SyntaxError.
//
// # Line positions
//
// Every mapping knows the 1-based source line it starts on (Map.Line), and every key the line it
// is written on (Map.KeyLine), so a program can edit a file a person wrote in the lines it owns
// alone. A key no document was read for has line 0. A key written twice keeps its first place and
// the line of its last write. A line ends where the parser ends one: at "\n", at "\r\n", at a lone
// "\r", and at NEL (U+0085), LS (U+2028) and PS (U+2029), so a caller that edits by line splits its
// bytes at each of these. The count starts at the bytes the reader was given: a caller that gives it a
// part of a file adds the lines before that part. LineAt reads the line of
// a path of keys and list indexes. No column and no byte offset is recorded: a caller that needs
// the bytes of a line reads them from its own source.
package ordered

import (
	"math"
	"slices"
)

// Map is a mapping that keeps the order its keys were first written in.
// A key written twice keeps its first position and takes its last value,
// and Repeats says where, for a reader that refuses it.
// A Map is used by its pointer and not copied.
type Map struct {
	// Line is the 1-based source line of the mapping, 0 when unknown.
	Line    int
	keys    []string
	held    []held         // what each of keys has, in their order
	index   map[string]int // each key's place in keys, nil up to searched keys
	repeats []Repeat
}

// held is what a Map has under a key: its value, and the line of its last write.
type held struct {
	val  any
	line int
}

// searched is how many keys a Map finds by a search in order; with more it has
// an index.
const searched = 8

// Repeat is a key written twice in one mapping of a YAML document: the
// line it was written on before (First), and the line it was written again
// on (Again).
type Repeat struct {
	Key          string
	First, Again int
}

// Repeats is every key the YAML document wrote twice in this mapping, in
// the order they were written again. The caller must not change the slice.
func (m *Map) Repeats() []Repeat { return m.repeats }

// Timestamp is a plain YAML scalar that YAML 1.1 reads as a date or time.
// It is kept apart from strings so that a schema expecting a string refuses it.
// YAML writes one in quotes, so it reads back as a string.
type Timestamp string

// NewMap returns an empty map that starts at the given source line.
func NewMap(line int) *Map { return &Map{Line: line} }

// Set stores v under k; line is the key's source line.
func (m *Map) Set(k string, v any, line int) {
	if i := m.at(k); i >= 0 {
		m.held[i] = held{v, line}
		return
	}
	m.keys = append(m.keys, k)
	m.held = append(m.held, held{v, line})
	switch {
	case m.index != nil:
		m.index[k] = len(m.keys) - 1
	case len(m.keys) > searched:
		m.index = make(map[string]int, len(m.keys))
		for i, key := range m.keys {
			m.index[key] = i
		}
	}
}

// at is the place of k in keys, -1 when it is absent.
func (m *Map) at(k string) int {
	if m.index == nil {
		return slices.Index(m.keys, k)
	}
	if i, ok := m.index[k]; ok {
		return i
	}
	return -1
}

// Keys returns the keys in order. The caller must not change the slice.
func (m *Map) Keys() []string { return m.keys }

// Len is the number of keys.
func (m *Map) Len() int { return len(m.keys) }

// Get returns the value under k and whether k is present.
func (m *Map) Get(k string) (any, bool) {
	if i := m.at(k); i >= 0 {
		return m.held[i].val, true
	}
	return nil, false
}

// KeyLine is the source line of key k, 0 when unknown. A line ends at "\n",
// "\r\n", a lone "\r", NEL, LS or PS, not at "\n" alone.
func (m *Map) KeyLine(k string) int {
	if i := m.at(k); i >= 0 {
		return m.held[i].line
	}
	return 0
}

// Str returns the string under k, or "" when k is absent or not a string.
func (m *Map) Str(k string) string {
	if s, ok := m.Val(k).(string); ok {
		return s
	}
	return ""
}

// List returns the list under k, or nil when k is absent or not a list.
func (m *Map) List(k string) []any {
	if l, ok := m.Val(k).([]any); ok {
		return l
	}
	return nil
}

// Sub returns the mapping under k, or nil when k is absent or not a mapping.
func (m *Map) Sub(k string) *Map {
	if s, ok := m.Val(k).(*Map); ok {
		return s
	}
	return nil
}

// Truthy reports whether the value under k is present and not empty: "", [],
// {}, nil, false and 0 are empty.
func (m *Map) Truthy(k string) bool {
	switch v := m.Val(k).(type) {
	case nil:
		return false
	case string:
		return v != ""
	case []any:
		return len(v) > 0
	case *Map:
		return v.Len() > 0
	case bool:
		return v
	case int64:
		return v != 0
	case float64:
		return v != 0
	default:
		return true
	}
}

// Maps returns the mappings in a list, skipping items that are not mappings.
func Maps(l []any) []*Map {
	out := make([]*Map, 0, len(l))
	for _, v := range l {
		if m, ok := v.(*Map); ok {
			out = append(out, m)
		}
	}
	return out
}

// Strings returns the strings in a list, skipping items that are not strings.
func Strings(l []any) []string {
	out := make([]string, 0, len(l))
	for _, v := range l {
		if s, ok := v.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

// LineAt returns the source line of the value at path below v: the deepest
// line known on the way down, 0 when none is known.
func LineAt(v any, path []string) int {
	line := 0
	if m, ok := v.(*Map); ok {
		line = m.Line
	}
	for _, seg := range path {
		switch cur := v.(type) {
		case *Map:
			next, ok := cur.Get(seg)
			if !ok {
				return line
			}
			if l := cur.KeyLine(seg); l > 0 {
				line = l
			}
			v = next
		case []any:
			i, ok := index(seg, len(cur))
			if !ok {
				return line
			}
			v = cur[i]
			if m, ok := v.(*Map); ok && m.Line > 0 {
				line = m.Line
			}
		default:
			return line
		}
	}
	return line
}

func index(seg string, n int) (int, bool) {
	i := 0
	if seg == "" {
		return 0, false
	}
	for _, r := range seg {
		if r < '0' || r > '9' {
			return 0, false
		}
		i = i*10 + int(r-'0')
		if i >= n {
			return 0, false
		}
	}
	return i, true
}

// Plain converts v to the plain Go values a JSON Schema validator reads:
// map[string]any, []any, string, bool, int64, float64 and nil. A value with no
// JSON form (a Timestamp, NaN or an infinity) becomes a one-key object
// {"$yaml": text}, which any string, number or enum schema refuses.
func Plain(v any) any {
	switch x := v.(type) {
	case *Map:
		out := make(map[string]any, x.Len())
		for i, k := range x.keys {
			out[k] = Plain(x.held[i].val)
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, e := range x {
			out[i] = Plain(e)
		}
		return out
	case Timestamp:
		return map[string]any{"$yaml": string(x)}
	case float64:
		if math.IsNaN(x) || math.IsInf(x, 0) {
			return map[string]any{"$yaml": FloatRepr(x)}
		}
		return x
	default:
		return v
	}
}

// Val returns the value under k, or nil when k is absent.
func (m *Map) Val(k string) any {
	v, _ := m.Get(k)
	return v
}

// ValOr returns the value under k, or d when k is absent.
func (m *Map) ValOr(k string, d any) any {
	if v, ok := m.Get(k); ok {
		return v
	}
	return d
}
