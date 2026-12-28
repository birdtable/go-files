package ordered

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

// TestUnitsAreCountedBeforeWhatTheyCountIsRead: a list, a mapping and a key whose units are more than
// the budget has left are refused by the budget, and not by a tag inside them; with units enough the
// tag is what is refused.
//
// What it costs when this fails: a document past the budget is refused for another reason than the
// budget.
func TestUnitsAreCountedBeforeWhatTheyCountIsRead(t *testing.T) {
	t.Parallel()
	text := func(s string) *yaml.Node {
		return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: s, Style: yaml.DoubleQuotedStyle}
	}
	tagged := &yaml.Node{Kind: yaml.ScalarNode, Tag: "!mine", Value: "", Style: yaml.TaggedStyle}
	for name, c := range map[string]struct {
		n     *yaml.Node
		units int
	}{
		"a list of 10":                  {&yaml.Node{Kind: yaml.SequenceNode, Content: slices.Repeat([]*yaml.Node{tagged}, 10)}, 3 + 10},
		"a mapping of 10":               {&yaml.Node{Kind: yaml.MappingNode, Content: slices.Repeat([]*yaml.Node{text(""), tagged}, 10)}, 7 + 10*5},
		"a key of 50 bytes":             {&yaml.Node{Kind: yaml.MappingNode, Content: []*yaml.Node{text(strings.Repeat("k", 50)), tagged}}, 7 + 5 + 50},
		"an alias of a key of 50 bytes": {&yaml.Node{Kind: yaml.MappingNode, Content: []*yaml.Node{{Kind: yaml.AliasNode, Alias: text(strings.Repeat("k", 50))}, tagged}}, 7 + 5 + 50},
	} {
		for _, textKeys := range []bool{false, true} {
			for left, want := range map[int]string{c.units - 1: "aliases expand to more than", c.units: "tag !mine is not supported"} {
				_, err := (&converter{left: left, alias: 3, textKeys: textKeys}).convert(c.n, 0)
				if se, ok := errors.AsType[*SyntaxError](err); !ok || !strings.Contains(se.Detail, want) {
					t.Errorf("%s with %d units left, textKeys %v: %v, want %q", name, left, textKeys, err, want)
				}
			}
		}
	}
}

// TestAValueLongerThanEachBooleanIsNone: scalarOf reads each word YAML 1.1 has for a boolean, one with
// a tag too, and a value one byte longer than the longest of them is no boolean and is not read.
//
// What it costs when this fails: a word that is a boolean goes unsaid by LooseSwitches, or a value
// longer than each of them is read.
func TestAValueLongerThanEachBooleanIsNone(t *testing.T) {
	t.Parallel()
	reads := 0
	read := func(n *yaml.Node) (any, error) {
		reads++
		return scalar(n)
	}
	for i, w := range strings.Split(boolWords, "|") {
		want := slices.Contains([]string{"yes", "true", "on"}, strings.ToLower(w))
		for _, n := range []*yaml.Node{
			{Kind: yaml.ScalarNode, Value: w},
			{Kind: yaml.ScalarNode, Tag: "!!bool", Style: yaml.TaggedStyle, Value: w},
		} {
			if b, ok := scalarOf(n, read); !ok || b != want {
				t.Errorf("%s, tag %q: %v, %v, want %v", w, n.Tag, b, ok, want)
			}
		}
		if reads != 2*(i+1) {
			t.Fatalf("%s: %d values read, want %d", w, reads, 2*(i+1))
		}
	}
	reads = 0
	for _, w := range []string{"falsey", "123456"} {
		if _, ok := scalarOf(&yaml.Node{Kind: yaml.ScalarNode, Value: w}, read); ok || reads != 0 {
			t.Errorf("%s: a boolean is %v after %d reads, want none and no read", w, ok, reads)
		}
	}
}
