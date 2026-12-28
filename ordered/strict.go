package ordered

import (
	"go.yaml.in/yaml/v3"
)

// ParseStrict reads one YAML document from a source the caller does not
// control. It is
// ParseYAML with every form that makes one place stand for another refused
// before anything is expanded: an anchor (&name), an alias (*name), a merge
// key (<<) and an explicit tag (!name or !!type). A key written twice in one
// mapping is refused too, with both lines, where ParseYAML keeps the last
// value. Each refusal is a SyntaxError that names the line. An empty document
// is nil. The non-specific tag, a "!" alone, is not refused: the parser drops
// it, so "! yes" is read as "yes" is, and ParseStrictScalars is what finds it.
//
// ParseYAML expands an alias where it stands; here none is ever followed.
func ParseStrict(data []byte) (any, error) {
	return parseChecked(data, false, &converter{})
}

// ParseStrict12 is ParseStrict with each plain scalar read by YAML 1.2's core
// schema, the reading of a tool that runs on that version: off is the text
// off, 010 is ten, a date is its text, and true is still a boolean. A quoted or
// block scalar is its text. The forms ParseStrict refuses are refused here, but
// what a scalar is follows this schema: the key off is text and is read, the
// key 1e3 is a number and is refused, and an integer int64 cannot hold is the
// float nearest to it. A number float64 cannot hold, as 1e999, is refused, and
// so is a number with more than 800 digits before its point, or one other than
// zero with more than five in an exponent with no minus; .inf is read. A scalar
// tagged "!" is read as if it had no tag, as ParseStrict reads it, where YAML
// 1.2 makes it text.
//
// The schema is 1.2's and the lines are 1.1's, as the parser under every reader
// here ends them: at \n, \r\n and a lone \r, and at NEL (U+0085), LS (U+2028)
// and PS (U+2029) too, which YAML 1.2 takes for characters of the line they are
// in. So a key after one of those three is a key here, and part of a comment or
// a text to a YAML 1.2 reader.
func ParseStrict12(data []byte) (any, error) {
	return parseChecked(data, false, &converter{core12: true})
}

// ParseAliased reads one YAML document a project owns and a tool of its own
// reads with anchors, such as a Taskfile that shares a vars block between
// tasks. It is ParseStrict with the anchor allowed, and the alias as a value: a
// merge key, an explicit tag and a key written twice in one mapping are refused
// as there, and so is every alias used as a key, whose word stands elsewhere.
// An alias is expanded where it stands, within the budget ParseYAML holds it
// to (the larger of 65,536 units and six for each byte of the document, where a
// mapping counts 8, a list 4, a key 4 and its length, any other scalar 1 and
// its length, and an alias 1), and a document past it is refused with a
// SyntaxError that names the line of the alias. An empty document is nil.
func ParseAliased(data []byte) (any, error) {
	return parseChecked(data, true, &converter{})
}

// ParseAliasedTextKeys is ParseAliased with the keys read as ParseTextKeys
// reads them, for a reader that may be given a workflow.
func ParseAliasedTextKeys(data []byte) (any, error) {
	return parseChecked(data, true, &converter{textKeys: true})
}

// parseChecked is what c makes of the one document in data once plain has
// passed it, with the budget for its aliases where they are allowed.
func parseChecked(data []byte, aliases bool, c *converter) (any, error) {
	n, err := decodeOne(data)
	if n == nil || err != nil {
		return nil, err
	}
	if err := plain(n, 0, aliases); err != nil {
		return nil, err
	}
	if aliases {
		c.budget = max(aliasFloor, aliasBudget*len(data))
		c.left = c.budget
	}
	return c.convert(n, 0)
}

// plain refuses, below n, each node that names or reuses another (unless
// aliases allows the anchor and the alias) and each key written twice in one
// mapping. An alias is not followed: the node it stands for is checked where
// it is written. An alias as a key is refused whatever aliases says, and a key
// that is a mapping or a list by its kind, before anything in it is.
func plain(n *yaml.Node, depth int, aliases bool) error {
	switch {
	case depth > maxDepth:
		return syntaxAt(n.Line, "nesting deeper than %d", maxDepth)
	case n.Kind == yaml.AliasNode && aliases:
		return nil
	case n.Kind == yaml.AliasNode:
		return syntaxAt(n.Line, "the alias *%s stands for a value written elsewhere; write the value out here", docWord(n.Value))
	case n.Anchor != "" && !aliases:
		return syntaxAt(n.Line, "the anchor &%s lets another place stand for this value; remove it", docWord(n.Anchor))
	case n.Tag == "!!merge":
		return syntaxAt(n.Line, "merge keys (<<) are not supported; write the keys out")
	case n.Style&yaml.TaggedStyle != 0:
		return syntaxAt(n.Line, "the tag %s is not read here; write the value without it", docWord(n.Tag))
	}
	seen := map[string]int{}
	for i, c := range n.Content {
		isKey := n.Kind == yaml.MappingNode && i%2 == 0
		if isKey && c.Kind == yaml.AliasNode {
			return syntaxAt(c.Line, "the alias *%s stands for a key written elsewhere; write the key out here", docWord(c.Value))
		}
		if isKey {
			if err := oneWordKey(c); err != nil {
				return err
			}
		}
		if err := plain(c, depth+1, aliases); err != nil {
			return err
		}
		if !isKey {
			continue
		}
		if first, again := seen[c.Value]; again {
			return syntaxAt(c.Line, "the key %s is written again, first at line %d", docWord(c.Value), first)
		}
		seen[c.Value] = c.Line
	}
	return nil
}
