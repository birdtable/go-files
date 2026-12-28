package ordered

import (
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

// A Switch is a value under a named key that ParseYAML reads as a boolean
// and that is not the plain word true or false: the line it is on, its key,
// and the word as written.
type Switch struct {
	Line       int
	Key, Value string
}

// LooseSwitches is each value under a key named in keys, in any mapping of
// the one YAML document in data, that ParseYAML reads as a boolean though it
// is not the plain, untagged word true or false: YAML 1.1's yes, no, on and
// off in each of their cases, True and FALSE, a !!bool tag, or an alias of
// one. YAML 1.2 reads yes, no, on and off as text, so a file that holds one is
// read one way by ParseYAML and another by a YAML 1.2 reader. A value that
// ParseYAML reads as no boolean is a schema's to refuse, not this. A document
// that every reader refuses before the parse, as for a value under more than
// 200 levels, is refused here too.
func LooseSwitches(data []byte, keys ...string) ([]Switch, error) {
	n, err := decodeOne(data)
	if n == nil || err != nil {
		return nil, err
	}
	var out []Switch
	looseSwitches(n, keys, 0, &out)
	return out, nil
}

// looseSwitches adds below n each loose switch under a key named in keys. It
// follows no alias down; the alias that is a key's value is read through to
// its scalar.
func looseSwitches(n *yaml.Node, keys []string, depth int, out *[]Switch) {
	if depth > maxDepth || n.Kind == yaml.AliasNode {
		return
	}
	if n.Kind == yaml.MappingNode {
		loosePairs(n, keys, out)
	}
	for _, c := range n.Content {
		looseSwitches(c, keys, depth+1, out)
	}
}

// loosePairs adds each loose switch among the pairs of the mapping n, read
// through an alias that is a pair's key or its value: an alias's own Value is
// the anchor's name, and no word of the document's data.
func loosePairs(n *yaml.Node, keys []string, out *[]Switch) {
	for i := 0; i+1 < len(n.Content); i += 2 {
		k, at := stoodFor(n.Content[i]), n.Content[i+1].Line
		v := stoodFor(n.Content[i+1])
		if k.Kind != yaml.ScalarNode || v.Kind != yaml.ScalarNode || !slices.Contains(keys, k.Value) {
			continue
		}
		if b, isBool := scalarOf(v, scalar); isBool && !plainWord(v, b) {
			*out = append(*out, Switch{Line: at, Key: k.Value, Value: v.Value})
		}
	}
}

// longestBool is the length of the longest of boolWords.
func longestBool() int {
	n := 0
	for w := range strings.SplitSeq(boolWords, "|") {
		n = max(n, len(w))
	}
	return n
}

// scalarOf is the boolean read makes of the scalar n, and whether it makes one.
// One longer than each word for a boolean is none, and is not read.
func scalarOf(n *yaml.Node, read func(*yaml.Node) (any, error)) (bool, bool) {
	if len(n.Value) > longestBool() {
		return false, false
	}
	v, err := read(n)
	if err != nil {
		return false, false
	}
	b, isBool := v.(bool)
	return b, isBool
}

// plainWord is whether n is written as the plain, untagged word for b.
func plainWord(n *yaml.Node, b bool) bool {
	word := "false"
	if b {
		word = "true"
	}
	return n.Style == 0 && n.Value == word
}
