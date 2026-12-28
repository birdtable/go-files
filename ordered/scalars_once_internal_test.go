package ordered

import (
	"fmt"
	"strings"
	"testing"
)

// twoReads is what ParseStrictScalars answers, made of two reads: the value by
// ParseStrict, and the scalars by a decode of their own.
func twoReads(data []byte) (any, []Scalar, error) {
	v, err := ParseStrict(data)
	if v == nil || err != nil {
		return nil, nil, err
	}
	n, err := decodeOne(data)
	if n == nil || err != nil {
		return nil, nil, err
	}
	w := scalarWalk{lines: sourceLines(string(data))}
	if err := w.walk(n, false); err != nil {
		return nil, nil, err
	}
	return v, w.out, nil
}

// shown is a value with each type, order and line it holds, as text, so a NaN
// compares with itself.
func shown(v any) string {
	switch x := v.(type) {
	case *Map:
		var b strings.Builder
		fmt.Fprintf(&b, "map@%d%v{", x.Line, x.Repeats())
		for _, k := range x.Keys() {
			fmt.Fprintf(&b, "%q@%d:%s,", k, x.KeyLine(k), shown(x.Val(k)))
		}
		return b.String() + "}"
	case []any:
		var b strings.Builder
		for _, e := range x {
			b.WriteString(shown(e) + ",")
		}
		return "[" + b.String() + "]"
	}
	return fmt.Sprintf("%T(%v)", v, v)
}

// answer is all ParseStrictScalars answers, as text.
func answer(v any, scalars []Scalar, err error) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s\n%T %v\n", shown(v), err, err)
	for _, s := range scalars {
		fmt.Fprintf(&b, "%q %d %t %t %q %s %s\n", s.Text, s.Line, s.Key, s.Plain, s.Tag, shown(s.Read11), shown(s.Read12))
	}
	return b.String()
}

// TestOneDecodeAnswersAsTwoReadsDo: each document below, and each start of it cut after any byte, a
// file still being written among them, gives the value, the scalars and the refusal that two reads
// give.
//
// What it costs when this fails: the value and the scalars of one call are not of the same
// document, or a refusal names another place than ParseStrict's.
func TestOneDecodeAnswersAsTwoReadsDo(t *testing.T) {
	t.Parallel()
	docs := map[string]string{
		"two documents":    "a: 1\n---\nb: 2\n",
		"nothing":          "",
		"a comment alone":  "# nothing here\n",
		"a marker alone":   "---\n",
		"a null":           "null\n",
		"one scalar":       "yes\n",
		"a list":           "- a\n- [b, {c: d}]\n",
		"anchor and alias": "a: &x 1\nb: *x\n",
		"anchor alone":     "a: &x 1\n",
		"a key twice":      "a: 1\nb: 2\na: 3\n",
		"a merge key":      "a:\n  <<: {b: 1}\n",
		"a tag":            "a: !!str 1\n",
		"a custom tag":     "a: !thing 1\n",
		"the bare tag":     "a: ! yes\nb: ! \"no\"\n",
		"switches":         "a: yes\nb: no\nc: on\nd: off\ny: n\n",
		"numbers":          "a: 010\nb: 0o10\nc: 0x1F\nd: 1_000\ne: 0b11\nf: 1e3\ng: .nan\nh: -.inf\ni: 99999999999999999999\n",
		"dates":            "a: 2026-12-23\nb: 2026-12-23T13:00:00Z\n",
		"styles":           "a: 'yes'\nb: \"010\"\nc: |\n  on\nd: >\n  off\n",
		"a number key":     "1: a\n",
		"a list key":       "? [a]\n: b\n",
		"CR LF":            "a: yes\r\nb:\r\n  - ! on\r\n",
		"byte order mark":  "\uFEFFa: ! yes\n",
		"other breaks":     "a: 1\u0085b: ! 2\u2028c: 3\n",
		"not UTF-8":        "a: \xff\n",
		"a syntax error":   "a: [\n",
		"a tab indent":     "a:\n\tb: 1\n",
		"deep nesting":     "a: " + strings.Repeat("[", 500) + strings.Repeat("]", 500) + "\n",
		"very deep":        strings.Repeat("[", 20000),
	}
	read := 0
	for name, doc := range docs {
		from := 0
		if len(doc) > 2000 {
			from = len(doc) // the starts of a long run of one byte are that byte again
		}
		for end := from; end <= len(doc); end++ {
			data := []byte(doc[:end])
			v, scalars, err := ParseStrictScalars(data)
			if want, got := answer(twoReads(data)), answer(v, scalars, err); got != want {
				t.Errorf("%s, cut to %d bytes:\ntwo reads %s\none       %s", name, end, want, got)
			}
			if len(scalars) > 0 {
				read++
			}
		}
	}
	if read < 100 {
		t.Fatalf("only %d of the documents held a scalar, so the scalars are hardly held", read)
	}
}
