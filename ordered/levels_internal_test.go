package ordered

import (
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

// everyReader is each reader by its name, and LooseSwitches.
func everyReader() map[string]func([]byte) error {
	valueOnly := func(read func([]byte) (any, error)) func([]byte) error {
		return func(data []byte) error {
			_, err := read(data)
			return err
		}
	}
	return map[string]func([]byte) error{
		"ParseStrict":          valueOnly(ParseStrict),
		"ParseStrict12":        valueOnly(ParseStrict12),
		"ParseAliased":         valueOnly(ParseAliased),
		"ParseAliasedTextKeys": valueOnly(ParseAliasedTextKeys),
		"ParseYAML":            valueOnly(ParseYAML),
		"ParseTextKeys":        valueOnly(ParseTextKeys),
		"ParseStrictScalars": func(data []byte) error {
			_, _, err := ParseStrictScalars(data)
			return err
		},
		"LooseSwitches": func(data []byte) error {
			_, err := LooseSwitches(data, "a")
			return err
		},
	}
}

// opening is one way to write a value under n levels.
type opening struct {
	name string
	text func(n int) string
	line int  // the line the value of 201 levels is on, or the empty value before it
	keys bool // a key is a mapping or a list, which LooseSwitches alone reads
}

func openings() []opening {
	around := func(open, shut string) func(int) string {
		return func(n int) string { return strings.Repeat(open, n) + "x" + strings.Repeat(shut, n) + "\n" }
	}
	further := func(entry string) func(int) string {
		return func(n int) string {
			var b strings.Builder
			for i := range n {
				b.WriteString(strings.Repeat(" ", i) + entry + "\n")
			}
			return b.String() + strings.Repeat(" ", n) + "x\n"
		}
	}
	return []opening{
		{name: "mappings, each further in", text: further("a:"), line: 201},
		{name: "lists, each further in", text: further("-"), line: 201},
		{name: "a list at its mapping's own column", text: func(n int) string {
			var b strings.Builder
			for i := range n {
				if i%2 == 0 {
					b.WriteString("a:\n" + strings.Repeat(" ", i))
				} else {
					b.WriteString("- ")
				}
			}
			return b.String() + " x\n"
		}, line: 101},
		{name: "dashes on one line", text: around("- ", ""), line: 1},
		{name: "question marks on one line", text: around("? ", ""), line: 1, keys: true},
		{name: "square brackets", text: around("[", "]"), line: 1},
		{name: "square brackets over lines", text: around("[\n", "]\n"), line: 202},
		{name: "braces", text: around("{a: ", "}"), line: 1},
		{name: "a pair in square brackets", text: func(n int) string {
			return strings.Repeat("[", n%2) + strings.Repeat("[a: ", n/2) + "x" + strings.Repeat("]", n/2+n%2) + "\n"
		}, line: 1},
		{name: "square brackets as a key", text: func(n int) string {
			return strings.Repeat("[", n-1) + "x" + strings.Repeat("]", n-1) + ": b\n"
		}, line: 1, keys: true},
		{name: "square brackets as a key in square brackets", text: func(n int) string {
			return "[" + strings.Repeat("[", n-2) + "x" + strings.Repeat("]", n-2) + ": b]\n"
		}, line: 1, keys: true},
		{name: "braces as a key in braces", text: around("{? ", "}"), line: 1, keys: true},
	}
}

// TestEachWayToOpenALevelIsHeldAtTheSameDepth: a value under 200 levels is read and one under 201 is
// refused with its line, by every reader and LooseSwitches, whichever way the levels are written.
// Where a key is a mapping or a list a reader refuses 200 too, for that and not for the depth.
//
// What it costs when this fails: for one way to write a level, 201 are not refused with their line, or
// 200 are not read.
func TestEachWayToOpenALevelIsHeldAtTheSameDepth(t *testing.T) {
	t.Parallel()
	for _, way := range openings() {
		for name, read := range everyReader() {
			err := read([]byte(way.text(maxDepth)))
			if way.keys && name != "LooseSwitches" {
				if err == nil || strings.Contains(err.Error(), "nesting deeper") {
					t.Errorf("%s of 200 levels, %s: %v, want the key refused", name, way.name, err)
				}
			} else if err != nil {
				t.Errorf("%s of 200 levels, %s: %v, want them read", name, way.name, err)
			}
			want := fmt.Sprintf("yaml: line %d: nesting deeper than 200", way.line)
			if err := read([]byte(way.text(maxDepth + 1))); !errors.Is(err, ErrSyntax) || err.Error() != want {
				t.Errorf("%s of 201 levels, %s: %v, want %q", name, way.name, err, want)
			}
		}
	}
}

// TestAnEmptyListTakesNoLevelOfItsOwn: the limit is on how deep a value lies, so 201 brackets with
// nothing in the last are read, as that list lies under 200, and 202 are refused.
//
// What it costs when this fails: a document that was read is refused.
func TestAnEmptyListTakesNoLevelOfItsOwn(t *testing.T) {
	t.Parallel()
	for name, read := range everyReader() {
		if err := read([]byte(strings.Repeat("[", 201) + strings.Repeat("]", 201))); err != nil {
			t.Errorf("%s of 201 brackets: %v, want them read", name, err)
		}
		if err := read([]byte(strings.Repeat("[", 202) + strings.Repeat("]", 202))); err == nil {
			t.Errorf("%s of 202 brackets: read, want them refused", name)
		}
	}
}

// TestTooManyLevelsAreRefusedBeforeTheParse: each document ends in another fault, and the depth is what
// every reader and LooseSwitches name. The levels may be a second document's. In the last, comment
// lines follow the levels, and the line named is that of the levels.
//
// What it costs when this fails: a document here is not refused for its depth, or the refusal names
// another line.
func TestTooManyLevelsAreRefusedBeforeTheParse(t *testing.T) {
	t.Parallel()
	comments := strings.Repeat("- ", 201) + "x\n# a\n # b\n]\n"
	for doc, line := range map[string]int{
		strings.Repeat("[", 201) + "x":              1,
		"a\n---\n" + strings.Repeat("[", 201) + "x": 3,
		strings.Repeat("{a: ", 201) + "x":           1,
		strings.Repeat("- ", 201) + "x\n]\n":        1,
		strings.Repeat("? ", 201) + "x\n]\n":        1,
		comments:                                    1,
	} {
		want := fmt.Sprintf("yaml: line %d: nesting deeper than 200", line)
		for name, read := range everyReader() {
			if err := read([]byte(doc)); err == nil || err.Error() != want {
				t.Errorf("%s of %.12q and on: %v, want %q", name, doc, err, want)
			}
		}
	}
	l := newLevels(comments)
	for l.deepest <= maxDepth && l.next() {
	}
	if l.line != 1 || l.deepest != maxDepth+1 {
		t.Errorf("the count ends on line %d at %d levels, want line 1 at 201", l.line, l.deepest)
	}
}

// keylessDocs is each document where a list ends right after a "?", with the line of the "?".
func keylessDocs() map[string]int {
	return map[string]int{
		"[?]":                          1,
		"[? ]":                         1,
		"[?\n]":                        1,
		"[?\t]\n":                      1,
		"a: b\nc: [d,\n  ? # e\n\n  ]": 3,
		"{a: [?]}":                     1,
		"- a\n- [[?], b]\n":            2,
		"[?],[?]]]":                    1,
		"[?]: 'x']":                    1,
		"[?],[?],[x]]]":                1,
		"[[?],[?],[x]]]]":              1,
	}
}

// TestAQuestionMarkWithNoKeyInAListIsRefusedBeforeTheParse: a "?" in a list whose "]" comes next is
// refused with the line of the "?", by every reader and LooseSwitches, whatever blanks, line ends and
// comments stand between the two. A "?" with a key after it is read, and so is one in a text, and
// LooseSwitches reads one with no key in braces.
//
// What it costs when this fails: such a list is not refused, or a document that was read is.
func TestAQuestionMarkWithNoKeyInAListIsRefusedBeforeTheParse(t *testing.T) {
	t.Parallel()
	for name, read := range everyReader() {
		for doc, line := range keylessDocs() {
			want := fmt.Sprintf("yaml: line %d: a \"?\" in a list has no key after it; write the key, or leave the \"?\" out", line)
			if err := read([]byte(doc)); !errors.Is(err, ErrSyntax) || err.Error() != want {
				t.Errorf("%s of %.20q: %v, want %q", name, doc, err, want)
			}
		}
		for _, doc := range []string{"[? a]", "[? # b\n a]", "[\"?\"]", "['a?' ]", "a: b?]\n", "[a] # ?]\n"} {
			if err := read([]byte(doc)); err != nil {
				t.Errorf("%s of %q: %v, want it read", name, doc, err)
			}
		}
	}
	if _, err := LooseSwitches([]byte("{?}")); err != nil {
		t.Errorf("LooseSwitches of a ? in braces: %v, want it read", err)
	}
}

// TestATextOpensNoLevel: brackets, dashes and question marks inside a text of each kind, a comment
// and a tag open nothing, so the document is read, and what follows it is counted as if they were
// not there.
//
// What it costs when this fails: a document is refused for what one of its texts says.
func TestATextOpensNoLevel(t *testing.T) {
	t.Parallel()
	// many is 201 of each thing that opens a level where it is no part of a text.
	many := strings.Repeat("[", 201) + strings.Repeat(" -", 201) + strings.Repeat(" ?", 201) + strings.Repeat(" {", 201)
	for _, c := range []struct{ name, doc string }{
		{"single quotes", "a: '" + many + "'\nb: [x]\n"},
		{"single quotes with a quote in them", "a: 'it''s " + many + "'\nb: [x]\n"},
		{"double quotes", "a: \"" + many + "\"\nb: [x]\n"},
		{"double quotes with a quote in them", "a: \"\\\" " + many + "\"\nb: [x]\n"},
		{"double quotes with a backslash at their end", "a: \"" + many + "\\\\\"\nb: [x]\n"},
		{"quotes over lines", "a: \"b\n  " + many + "\n  c\"\nb: [x]\n"},
		{"quotes as a key", "? \"" + many + "\"\n: a\nb: [x]\n"},
		{"quotes in brackets", "a: ['" + many + "', \"" + many + "\"]\nb: [x]\n"},
		{"a literal text", "a: |\n  " + many + "\n  " + many + "\nb: [x]\n"},
		{"a folded text", "a: >-\n  " + many + "\n\n  " + many + "\nb: [x]\n"},
		{"a literal text that says its column", "a: |1-\n   " + many + "\n " + many + "\nb: [x]\n"},
		{"a literal text after empty lines", "a: |+ # " + many + "\n\n  \n  " + many + "\nb: [x]\n"},
		{"a literal text in a list", "a:\n- |\n " + many + "\n- x\nb: [x]\n"},
		{"a plain text", "a: x" + many + "\nb: [x]\n"},
		{"a plain text over lines", "a: x\n  " + many + "\n\n - x\nb: [x]\n"},
		{"a plain text with a dash first", "a: -" + many + "\nb: [x]\n"},
		{"a comment", "# " + many + "\na: x # " + many + "\n  # " + many + "\nb: [x] # " + many + "\n"},
	} {
		for name, read := range everyReader() {
			if err := read([]byte(c.doc)); err != nil {
				t.Errorf("%s of %s: %v, want it read", name, c.name, err)
			}
		}
		if got, want := counted(c.doc), 2; got != want {
			t.Errorf("%s: %d levels counted, want %d", c.name, got, want)
		}
	}
	// A reader refuses this tag, and LooseSwitches has no view of it.
	if _, err := LooseSwitches([]byte("a: !" + strings.Repeat("[", 201) + " x\n")); err != nil {
		t.Errorf("LooseSwitches of a tag: %v, want it read", err)
	}
}

// counted is how deep levels finds the deepest value of doc.
func counted(doc string) int {
	l := newLevels(doc)
	for l.next() {
	}
	return l.deepest
}

// treeDepth is how deep the deepest node below n lies, where n lies at depth.
func treeDepth(n *yaml.Node, depth int) int {
	deepest := depth
	for _, c := range n.Content {
		deepest = max(deepest, treeDepth(c, depth+1))
	}
	return deepest
}

// levelDocs is each document with how deep its deepest value lies.
func levelDocs() map[string]int {
	return map[string]int{
		"a":                               0,
		"[]":                              0,
		"--- |\n - a\n":                   0,
		"[[]]":                            1,
		"[a]":                             1,
		"{a, b}":                          1,
		"a: b":                            1,
		"? a":                             1,
		"-":                               1,
		"! [a]":                           1,
		"&x [a]":                          1,
		"---\n[a]\n":                      1,
		"\"a\": 'b'":                      1,
		"&x a: b\nc: *x\n":                1,
		"a: -b\nc: ?d\ne: :f\n":           1,
		"a: b\n  - c\n":                   1,
		"a: |\n - b\n - c\nd: e\n":        1,
		"- |\n - b\n":                     1,
		"a: # [\n  b\n":                   1,
		"a: b # c: d\n":                   1,
		"{?}":                             1,
		"[? a]":                           2,
		"[?, : [a]]":                      3,
		"[? : : [a]]":                     3,
		"%YAML 1.1\n---\na: b\n...\n":     1,
		"a:\n- b":                         2,
		"a:\n - b":                        2,
		"a:\r- b\r":                       2,
		"a:\r\n- b\r\n":                   2,
		"a:\u0085- b\u0085":               2,
		"a: b # c\u2028d:\u2029- e\u2028": 2,
		"[a: b]":                          2,
		"[a: ]":                           2,
		"[? a: b]":                        2,
		"[[a], b: c]":                     2,
		"[a: b, [c]]":                     2,
		"[a, b: c]":                       2,
		"[a]: b":                          2,
		"{a: b}: c":                       2,
		"{a: {b: c}}":                     2,
		"{[a]: b}":                        2,
		"? a\n: - b\n":                    2,
		"? - a\n: b\n":                    2,
		"? a: b\n: c\n":                   2,
		"a: !!map {b: c}":                 2,
		"- a\n-\n- - b\n":                 2,
		"- - a\n  - b\n- c\n":             2,
		"- - a: b\n":                      3,
		"- a: b\n  c: [d]\n":              3,
		"a:\n- b\nc:\n- - d\n":            3,
		"a:\n  b:\n    c: 1\nd: 2\n":      3,
		"[[a: b], [[c]]]":                 3,
		"a:\n  b: 'c\n''d'\n  e: [f]\n":   3,
		"[[a]: b]":                        3,
		"a:\n  b:\n    c: 'd\n''e'\n    f: [g]\n": 4,
		"[[a], b]: c":                        3,
		"[a, [b, c]: d]":                     3,
		"[a: [b], [c]]":                      3,
		"[\n  a: b,\n  [c]: d\n]":            3,
		"a: [b,\n c: d]":                     3,
		"x: {? [a]}":                         3,
		"a:\n  - b: |\n     - c\n    d: e\n": 3,
	}
}

// TestTheCountIsTheDepthOfTheParsersTree: how deep the count finds a document is how deep its deepest
// node lies in the tree the parser makes of it, for every form that opens a level or closes one.
//
// What it costs when this fails: for a document here, the count is not the depth of its deepest node.
func TestTheCountIsTheDepthOfTheParsersTree(t *testing.T) {
	t.Parallel()
	for doc, want := range levelDocs() {
		var root yaml.Node
		if err := yaml.Unmarshal([]byte(doc), &root); err != nil {
			t.Errorf("%q: the parser refuses it: %v", doc, err)
			continue
		}
		if tree := treeDepth(root.Content[0], 0); tree != want {
			t.Errorf("%q: the tree is %d deep, want %d", doc, tree, want)
		}
		if got := counted(doc); got != want {
			t.Errorf("%q: %d levels counted, want %d", doc, got, want)
		}
	}
}

// FuzzLevels holds the count to the parser's tree on any one document the parser reads. It runs in
// CI's daily run; go test runs its seeds.
func FuzzLevels(f *testing.F) {
	for doc := range levelDocs() {
		f.Add([]byte(doc))
	}
	for doc := range keylessDocs() {
		f.Add([]byte(doc))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		if utf8Only(data) != nil {
			return
		}
		text := strings.TrimPrefix(string(data), byteOrderMark)
		if fewTagLines(text) != nil {
			return
		}
		l := newLevels(text)
		for l.next() {
		}
		got := l.deepest
		if l.keyless > 0 || got > 10*maxDepth {
			return // refused: a "?" with no key, or far past the limit
		}
		dec := yaml.NewDecoder(strings.NewReader(string(data)))
		var root, second yaml.Node
		if dec.Decode(&root) != nil || !errors.Is(dec.Decode(&second), io.EOF) {
			return
		}
		if want := treeDepth(root.Content[0], 0); got != want {
			t.Fatalf("%q: %d levels counted, and the parser's tree is %d deep", data, got, want)
		}
	})
}

// TestALineEndsWhereTheParserEndsOne: a line ends at CR LF, taken as one, at LF, at a lone CR, and at
// NEL, LS and PS, and at nothing else: not at VT or FF, nor at a character that starts with the same
// byte as one of them.
//
// What it costs when this fails: a line is counted that the parser does not have, or missed, so each
// place after it is another's.
func TestALineEndsWhereTheParserEndsOne(t *testing.T) {
	t.Parallel()
	for text, want := range map[string]int{
		"\n": 1, "\r": 1, "\r\n": 2, "\n\r": 1, "\r\r": 1, "\u0085": 2, "\u2028": 3, "\u2029": 3,
		"": 0, "a\n": 0, "\v": 0, "\f": 0, "\u0080": 0, "\u00A0": 0, "\u2027": 0, "\u202A": 0,
	} {
		if got := lineEnd(text); got != want {
			t.Errorf("lineEnd(%q) = %d, want %d", text, got, want)
		}
	}
	for text, want := range map[string][]string{
		"":                            {""},
		"a":                           {"a"},
		"a\n":                         {"a", ""},
		"a\r\n\r\nb":                  {"a", "", "b"},
		"a\n\rb":                      {"a", "", "b"},
		"é\u0085à\u2028\u2029ü":       {"é", "à", "", "ü"},
		byteOrderMark + "a\nb":        {"a", "b"},
		"a\v\f\u00A0b":                {"a\v\f\u00A0b"},
		"a" + byteOrderMark + "\rb\r": {"a" + byteOrderMark, "b", ""},
	} {
		var got []string
		for _, line := range sourceLines(text) {
			got = append(got, string(line))
		}
		if !slices.Equal(got, want) {
			t.Errorf("sourceLines(%q) = %q, want %q", text, got, want)
		}
	}
}

// tagLines are lines of n bytes that begin with %TAG: one of a long prefix, one of a long handle, and
// one whose comment has characters of two bytes.
func tagLines(n int) []string {
	return []string{
		"%TAG !a! !" + strings.Repeat("p", n-10),
		"%TAG !" + strings.Repeat("h", n-9) + "! !",
		"%TAG !a! ! #" + strings.Repeat("é", n/2-6) + strings.Repeat("c", n%2),
	}
}

// TestManyTagDirectivesAreRefusedBeforeTheParse: 16 lines that begin with %TAG are read and a 17th is
// refused, and such a line of 256 bytes is read and one of 257 refused, each with its line, by every
// reader and LooseSwitches, whichever line end follows and with a byte order mark before the first or
// none. Each refused document ends in another fault, and the limit is what is named. A %TAG that is
// not the start of a line does not count.
//
// What it costs when this fails: a document with a 17th such line or a longer one is read, or one
// within both limits is refused.
func TestManyTagDirectivesAreRefusedBeforeTheParse(t *testing.T) {
	t.Parallel()
	lines := func(n int, end, rest string) string {
		var b strings.Builder
		for i := range n {
			fmt.Fprintf(&b, "%%TAG !t%d! !%s", i, end)
		}
		return b.String() + "---" + end + rest
	}
	const (
		many = "yaml: line 17: more than 16 lines begin with %TAG; write each tag out where it is used"
		long = "yaml: line %d: a line that begins with %%TAG has more than 256 bytes; write each tag out where it is used"
	)
	for name, read := range everyReader() {
		check := func(doc, want string) {
			t.Helper()
			err := read([]byte(doc))
			if want == "" && err != nil {
				t.Errorf("%s of %.40q and on: %v, want it read", name, doc, err)
			}
			if want != "" && (err == nil || err.Error() != want) {
				t.Errorf("%s of %.40q and on: %v, want %q", name, doc, err, want)
			}
		}
		for _, end := range []string{"\n", "\r", "\r\n", "\u0085", "\u2028", "\u2029"} {
			for _, mark := range []string{"", byteOrderMark} {
				check(mark+lines(16, end, "a: b"), "")
				check(mark+lines(17, end, "]"), many)
				for _, line := range tagLines(256) {
					check(mark+line+end+"---"+end+"a: b", "")
					check(mark+"%TAG !z! !"+end+line+end+"---"+end+"a: b", "")
				}
				for _, line := range tagLines(257) {
					check(mark+line+end+"---"+end+"]", fmt.Sprintf(long, 1))
					check(mark+"%TAG !z! !"+end+line+end+"---"+end+"]", fmt.Sprintf(long, 2))
				}
			}
		}
		for _, doc := range []string{
			"a:\n" + strings.Repeat(" - \"%TAG\"\n", 17),
			"a: |\n" + strings.Repeat(" %TAG\n", 17),
			strings.Repeat("#%TAG\n", 17) + "a: b\n",
			"a: b" + strings.Repeat("%TAG", 17) + "\n",
			"a: \"" + strings.Repeat("%TAG", 65) + "\"\n",
		} {
			check(doc, "")
		}
	}
	if err := fewTagLines(strings.Repeat("%TAG\v", 17)); err != nil {
		t.Errorf("17 of %%TAG on one line: %v, want one line counted", err)
	}
}
