package ordered

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

// TestPlainRefusesAnAliasItMeets: every alias follows its anchor, so the anchor is refused first in
// any parsed text; this holds the alias's own refusal, which stands in case the walk or the library
// ever changes order.
//
// What it costs when this fails: should the parser or the walk change its order, an alias is
// followed by the reader that says it follows none.
func TestPlainRefusesAnAliasItMeets(t *testing.T) {
	t.Parallel()
	target := &yaml.Node{Kind: yaml.ScalarNode, Value: "1", Line: 1}
	alias := &yaml.Node{Kind: yaml.AliasNode, Value: "x", Alias: target, Line: 2}
	root := &yaml.Node{Kind: yaml.SequenceNode, Content: []*yaml.Node{target, alias}, Line: 1}
	err := plain(root, 0, false)
	if err == nil || !strings.Contains(err.Error(), "line 2: the alias *x stands for a value written elsewhere") {
		t.Errorf("plain = %v, want the alias at line 2 refused", err)
	}
	var se *SyntaxError
	if !errors.As(err, &se) || !se.Apart() || !strings.Contains(se.Said(strings.ToUpper), "the alias *X stands") {
		t.Errorf("plain = %v, want the alias's name said apart", err)
	}
	if err := plain(&yaml.Node{Kind: yaml.SequenceNode, Content: []*yaml.Node{target}}, 0, false); err != nil {
		t.Errorf("plain of the scalar alone = %v, want nil", err)
	}
}

// TestARefusalIsApartOnlyWhereEachWordIsKnown: a refusal given a plain string, or the parser's own
// error, does not say its words are apart, so its reader masks it whole.
//
// What it costs when this fails: a caller that hides private words takes a refusal as safe to show,
// and a word of the document is shown.
func TestARefusalIsApartOnlyWhereEachWordIsKnown(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		err  error
		want bool
	}{
		"a word and a number": {syntaxAt(2, "the key %s, first at line %d", docWord("x"), 1), true},
		"no word":             {syntax("a document of no words"), true},
		"a plain string":      {syntaxAt(2, "the key %s, first at line %d", "x", 1), false},
		"a word and a string": {syntax("the key %s is %s", docWord("x"), "x"), false},
		"the parser's error":  {syntax("%w", errors.New("x")), false},
	} {
		var se *SyntaxError
		if !errors.As(c.err, &se) || se.Apart() != c.want {
			t.Errorf("%s: %v apart = %v, want %v", name, c.err, !c.want, c.want)
		}
	}
	_, err := (&converter{}).convert(&yaml.Node{Kind: 99, Line: 4}, 0)
	var se *SyntaxError
	if !errors.As(err, &se) || !se.Apart() {
		t.Errorf("convert = %v, want a node of no known kind refused, its number apart", err)
	}
}

// TestSaidAsksEachWordOfARefusalWhoseWordsAreNotApart: where a refusal's words are not known apart,
// each word of its text is asked, with the quotes round it or the mark after it and without. One
// that say changes hides the text and leaves the line, and where it changes none the text is said
// whole. A number that is refused is among its words as the document writes it.
//
// What it costs when this fails: a word of the document is said past a mask that finds it only when
// it stands alone.
func TestSaidAsksEachWordOfARefusalWhoseWordsAreNotApart(t *testing.T) {
	t.Parallel()
	const hidden = "what is wrong is not shown, since a word of it may be private"
	alone := func(words ...string) func(string) string {
		return func(s string) string {
			if slices.Contains(words, s) {
				return "<name>"
			}
			return s
		}
	}
	unknown, unread := parserRefusal(t, "a: *zorbquux\n"), parserRefusal(t, "a: 1\nb: [\n")
	float, integer := parserRefusal(t, "a: 1\nk: -1_0.0E+999\n"), parserRefusal(t, "a: 1\nk: -9_223372036854775809\n")
	for name, c := range map[string]struct {
		err  error
		say  func(string) string
		want string
	}{
		"a word in quotes":              {unknown, alone("zorbquux"), hidden},
		"a word with its quotes":        {unknown, alone("'zorbquux'"), hidden},
		"no word of the parser's":       {unknown, alone("zorb"), "yaml: unknown anchor 'zorbquux' referenced"},
		"a word before a comma":         {syntaxAt(2, "the key %s, first at line %d", "x", 1), alone("x"), "line 2: " + hidden},
		"a plain string say leaves":     {syntaxAt(2, "the key %s, first at line %d", "x", 1), alone("y"), "line 2: the key x, first at line 1"},
		"the line the parser names":     {unread, alone("node"), "line 2: " + hidden},
		"a text of the parser's, whole": {unread, alone(), "yaml: line 2: did not find expected node content"},
		"a float as it is written":      {float, alone("-1_0.0E+999"), "line 2: " + hidden},
		"a float, whole":                {float, alone(), "line 2: float -1_0.0E+999: value out of range"},
		"an integer as it is written":   {integer, alone("-9_223372036854775809"), "line 2: " + hidden},
		"a refusal of a text alone":     {&SyntaxError{Detail: "line 3: the word x", Line: 3}, alone("x"), "line 3: " + hidden},
	} {
		se, ok := errors.AsType[*SyntaxError](c.err)
		if !ok {
			t.Fatalf("%s: %v", name, c.err)
		}
		if got := se.Said(c.say); got != c.want {
			t.Errorf("%s: said %q, want %q", name, got, c.want)
		}
	}
}

// TestARefusedFormKnowsItsLine: the refusal of a merge key, of a key that is not a string and of a tag
// the readers do not know has the line it is at, and so has that of a node of no known kind.
//
// What it costs when this fails: a program that shows where a file is wrong points at no line.
func TestARefusedFormKnowsItsLine(t *testing.T) {
	t.Parallel()
	for doc, want := range map[string]string{
		"a: 1\n<<: {b: 1}\n":   "yaml: line 2: merge keys (<<) are not supported; write the keys out",
		"a: 1\n2: b\n":         "yaml: line 2: a mapping key must be a string, got 2",
		"a: 1\nk: !mine x\n":   "yaml: line 2: tag !mine is not supported",
		"a: 1\nk:\n  1.5: x\n": "yaml: line 3: a mapping key must be a string, got 1.5",
	} {
		err := parserRefusal(t, doc)
		se, ok := errors.AsType[*SyntaxError](err)
		if !ok || !strings.HasPrefix(want, fmt.Sprintf("yaml: line %d: ", se.Line)) || err.Error() != want {
			t.Errorf("%q: %+v, want %q and its line", doc, se, want)
		}
	}
	_, err := (&converter{}).convert(&yaml.Node{Line: 9}, 0)
	if se, ok := errors.AsType[*SyntaxError](err); !ok || se.Line != 9 {
		t.Errorf("a node of no kind: %v, want a refusal at line 9", err)
	}
}

// TestARefusedNumberKnowsItsLine: the refusal of an integer or a float that does not fit has the line
// it is at.
//
// What it costs when this fails: a program that shows where a file is wrong points at no line.
func TestARefusedNumberKnowsItsLine(t *testing.T) {
	t.Parallel()
	for _, doc := range []string{"a: 1\nk: 1.0e+999\n", "a: 1\nk: 9223372036854775808\n"} {
		se, ok := errors.AsType[*SyntaxError](parserRefusal(t, doc))
		if !ok || se.Line != 2 {
			t.Errorf("%q: %+v, want a refusal at line 2", doc, se)
		}
	}
}

// parserRefusal is what ParseYAML refuses data with.
func parserRefusal(t *testing.T, data string) error {
	t.Helper()
	_, err := ParseYAML([]byte(data))
	if err == nil {
		t.Fatalf("%q was read", data)
	}
	return err
}

// TestPlainRefusesNestingDeeperThanTheCap: the walk refuses a value deeper than the depth convert
// stops at.
//
// What it costs when this fails: a value deeper than the cap is read.
func TestPlainRefusesNestingDeeperThanTheCap(t *testing.T) {
	t.Parallel()
	n := &yaml.Node{Kind: yaml.ScalarNode, Value: "x", Line: 9}
	for range maxDepth + 1 {
		n = &yaml.Node{Kind: yaml.SequenceNode, Content: []*yaml.Node{n}, Line: 9}
	}
	if err := plain(n, 0, false); err == nil || !strings.Contains(err.Error(), "nesting deeper than") {
		t.Errorf("plain = %v, want the depth refused", err)
	}
}
