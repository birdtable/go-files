package ordered

import (
	"errors"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

// nested is a scalar under n sequences, so the scalar lies at depth n.
func nested(n int) *yaml.Node {
	node := &yaml.Node{Kind: yaml.ScalarNode, Value: "x", Line: 9}
	for range n {
		node = &yaml.Node{Kind: yaml.SequenceNode, Content: []*yaml.Node{node}, Line: 9}
	}
	return node
}

// TestNestingIsHeldAtMaxDepthByEachWalkAndByTheParser: a scalar maxDepth deep is read by the plain
// walk, by the converter and by ParseYAML, and one level deeper is refused by each with a SyntaxError
// that has its line, in the cap's own words.
//
// What it costs when this fails: a value deeper than the cap is read, or one within it is refused.
func TestNestingIsHeldAtMaxDepthByEachWalkAndByTheParser(t *testing.T) {
	t.Parallel()
	text := func(n int) []byte { return []byte(strings.Repeat("[", n) + "x" + strings.Repeat("]", n)) }
	for _, c := range []struct {
		name string
		line int
		walk func(n int) error
	}{
		{"plain", 9, func(n int) error { return plain(nested(n), 0, false) }},
		{"convert", 9, func(n int) error {
			_, err := (&converter{}).convert(nested(n), 0)
			return err
		}},
		{"ParseYAML", 1, func(n int) error {
			_, err := ParseYAML(text(n))
			return err
		}},
	} {
		if err := c.walk(maxDepth); err != nil {
			t.Errorf("%s at maxDepth = %v", c.name, err)
		}
		err := c.walk(maxDepth + 1)
		se, ok := errors.AsType[*SyntaxError](err)
		if !ok || se.Line != c.line || !strings.Contains(err.Error(), "deeper than 200") {
			t.Errorf("%s at maxDepth+1 = %v, want the depth refused at line %d", c.name, err, c.line)
		}
	}
}
