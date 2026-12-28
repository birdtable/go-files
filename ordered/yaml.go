package ordered

import (
	"errors"
	"fmt"
	"io"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"
)

// A plain scalar is resolved by the YAML 1.1 tables, not YAML 1.2's, as most
// loaders in use resolve one: "yes" and "off" are booleans,
// "010" is octal and "2026-01-02" is a date. The patterns are PyYAML's (NOTICE).
var (
	reNull  = regexp.MustCompile(`^(?:~|null|Null|NULL|)$`)
	reBool  = regexp.MustCompile(`^(?:` + boolWords + `)$`)
	reInt   = regexp.MustCompile(`^(?:[-+]?0b[0-1_]+|[-+]?0[0-7_]+|[-+]?(?:0|[1-9][0-9_]*)|[-+]?0x[0-9a-fA-F_]+|[-+]?[1-9][0-9_]*(?::[0-5]?[0-9])+)$`)
	reFloat = regexp.MustCompile(`^(?:[-+]?(?:[0-9][0-9_]*)\.[0-9_]*(?:[eE][-+][0-9]+)?|\.[0-9_]+(?:[eE][-+][0-9]+)?|[-+]?[0-9][0-9_]*(?::[0-5]?[0-9])+\.[0-9_]*|[-+]?\.(?:inf|Inf|INF)|\.(?:nan|NaN|NAN))$`)
	reTime  = regexp.MustCompile(`^(?:[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]|[0-9][0-9][0-9][0-9]-[0-9][0-9]?-[0-9][0-9]?(?:[Tt]|[ \t]+)[0-9][0-9]?:[0-9][0-9]:[0-9][0-9](?:\.[0-9]*)?(?:[ \t]*(?:Z|[-+][0-9][0-9]?(?::[0-9][0-9])?))?)$`)
)

// boolWords are the words YAML 1.1 reads as a boolean, a | between two.
const boolWords = `yes|Yes|YES|no|No|NO|true|True|TRUE|false|False|FALSE|on|On|ON|off|Off|OFF`

// maxDepth is how many open mappings and lists a value may lie under, in the
// text and through its aliases; one under more is refused.
const maxDepth = 200

// aliasBudget is how many units the aliases of a document may expand to, for
// each byte of it, and aliasFloor the least they may expand to whatever its
// size. Each time an alias stands for a value, the value counts: a mapping
// mapUnits, a list listUnits, each key keyUnits and its length, any other
// scalar 1 and its length, and an alias in it 1. An alias that is a key counts
// as the key it stands for.
const (
	aliasBudget = 6
	aliasFloor  = 64 << 10
	mapUnits    = 8
	listUnits   = 4
	keyUnits    = 4
)

// maxTagLines is how many lines of a document may begin with %TAG, and
// maxTagLine how many bytes each of them may have; a document with more of
// either is refused.
const (
	maxTagLines = 16
	maxTagLine  = 256
)

// ErrSyntax marks a document that is not readable YAML.
var ErrSyntax = errors.New("yaml")

// SyntaxError is a document that is not readable YAML: Detail says where and
// why, with no prefix, for a person. It matches ErrSyntax.
type SyntaxError struct {
	Detail string
	// Line is the line the refusal is at, 0 when it is not known apart from
	// Detail, as for the parser's own errors.
	Line int
	err  error
	// format and args are what Detail was made of, for Said.
	format string
	args   []any
}

// docWord is a word of the document that a Detail writes out as it was read.
type docWord string

// Apart is whether Said finds each word of the document Detail writes out: the
// error was made of its parts, carries no text of the parser's, and each part is
// a docWord or a number.
func (e *SyntaxError) Apart() bool {
	return e.format != "" && e.err == nil && !slices.ContainsFunc(e.args, func(a any) bool {
		switch a.(type) {
		case docWord, int:
			return false
		}
		return true
	})
}

// Said is Detail with say laid on each word of the document it writes out, as
// the word was read. Where those words are not apart, say is asked of each word
// of Detail: it is Detail itself where say changes none, and else no word of it
// is said, only the line.
func (e *SyntaxError) Said(say func(string) string) string {
	if !e.Apart() {
		if changesAWord(e.Detail, say) {
			return lineSaid.FindString(strings.TrimPrefix(e.Detail, "yaml: ")) + unsaid
		}
		return e.Detail
	}
	args := slices.Clone(e.args)
	for i, a := range args {
		if w, ok := a.(docWord); ok {
			args[i] = say(string(w))
		}
	}
	return fmt.Errorf(e.format, args...).Error()
}

// unsaid stands for a Detail that is not said.
const unsaid = "what is wrong is not shown, since a word of it may be private"

// lineSaid is the line a Detail starts with.
var lineSaid = regexp.MustCompile(`^line [0-9]+: `)

// changesAWord is whether say changes a word of text, with the quotes round it,
// or the point, comma or colon after it, taken as part of it or not.
func changesAWord(text string, say func(string) string) bool {
	for _, gaps := range []string{" \t\r\n", " \t\r\n\"'`"} {
		words := strings.FieldsFunc(text, func(r rune) bool { return strings.ContainsRune(gaps, r) })
		for _, w := range words {
			bare := strings.TrimRight(w, ".,:;")
			if say(w) != w || bare != "" && say(bare) != bare {
				return true
			}
		}
	}
	return false
}

func (e *SyntaxError) Error() string { return ErrSyntax.Error() + ": " + e.Detail }

// Is makes a SyntaxError match ErrSyntax.
func (e *SyntaxError) Is(target error) bool { return target == ErrSyntax }

// Unwrap is the parser's own error under it, if any.
func (e *SyntaxError) Unwrap() error { return e.err }

// syntax is a SyntaxError, its detail written as fmt.Errorf writes it.
func syntax(format string, args ...any) error {
	inner := fmt.Errorf(format, args...)
	return &SyntaxError{Detail: inner.Error(), err: errors.Unwrap(inner), format: format, args: args}
}

// syntaxAt is a SyntaxError at line, its detail starting "line <line>: ".
func syntaxAt(line int, format string, args ...any) error {
	format, args = "line %d: "+format, append([]any{line}, args...)
	inner := fmt.Errorf(format, args...)
	return &SyntaxError{Detail: inner.Error(), Line: line, err: errors.Unwrap(inner), format: format, args: args}
}

// ParseYAML reads one YAML document. An empty document is nil.
func ParseYAML(data []byte) (any, error) {
	n, err := decodeOne(data)
	if n == nil || err != nil {
		return nil, err
	}
	c := converter{budget: max(aliasFloor, aliasBudget*len(data))}
	c.left = c.budget
	return c.convert(n, 0)
}

// ParseTextKeys reads one YAML document as GitHub reads a workflow: it is
// ParseYAML with every untagged scalar key taken as its text, so the key on
// is the name of a workflow's triggers and not YAML 1.1's true. Values are
// read as ParseYAML reads them.
func ParseTextKeys(data []byte) (any, error) {
	n, err := decodeOne(data)
	if n == nil || err != nil {
		return nil, err
	}
	c := converter{budget: max(aliasFloor, aliasBudget*len(data)), textKeys: true}
	c.left = c.budget
	return c.convert(n, 0)
}

// decodeOne is the root node of the one YAML document in data, nil for an
// empty document. Every reader goes through it, so what it refuses before the
// parse every reader refuses: data utf8Only refuses, more %TAG lines than
// maxTagLines or a longer one than maxTagLine, a value under more levels than
// maxDepth, and a "?" in a list with no key after it.
func decodeOne(data []byte) (*yaml.Node, error) {
	if err := utf8Only(data); err != nil {
		return nil, err
	}
	text := strings.TrimPrefix(string(data), byteOrderMark)
	if err := fewTagLines(text); err != nil {
		return nil, err
	}
	if err := fewLevels(text); err != nil {
		return nil, err
	}
	dec := yaml.NewDecoder(strings.NewReader(string(data)))
	var doc yaml.Node
	if err := dec.Decode(&doc); err != nil {
		if errors.Is(err, io.EOF) {
			return nil, nil
		}
		return nil, syntax("%w", err)
	}
	var more yaml.Node
	if err := dec.Decode(&more); !errors.Is(err, io.EOF) {
		return nil, syntax("expected a single document, found another after line %d", doc.Line)
	}
	if len(doc.Content) == 0 {
		return nil, nil
	}
	return doc.Content[0], nil
}

// converter turns a document's nodes into values. budget is how much its
// aliases may expand to, and left how much of it remains; alias is the
// line of the alias being expanded, 0 outside every alias. textKeys takes
// an untagged scalar key as its text, and core12 reads an untagged plain
// scalar by YAML 1.2's core schema.
type converter struct {
	budget, left, alias int
	textKeys, core12    bool
}

func (c *converter) convert(n *yaml.Node, depth int) (any, error) {
	if depth > maxDepth {
		return nil, tooDeep(n)
	}
	if err := c.spend(units(n)); err != nil {
		return nil, err
	}
	switch n.Kind {
	case yaml.ScalarNode:
		return c.scalar(n)
	case yaml.SequenceNode:
		return c.convertSeq(n, depth)
	case yaml.MappingNode:
		return c.convertMap(n, depth)
	case yaml.AliasNode:
		if c.alias == 0 {
			c.alias = n.Line
			defer func() { c.alias = 0 }()
		}
		if err := c.spend(1); err != nil {
			return nil, err
		}
		return c.convert(n.Alias, depth+1)
	case yaml.DocumentNode:
		if len(n.Content) == 0 {
			return nil, nil
		}
		return c.convert(n.Content[0], depth+1)
	default:
		return nil, syntaxAt(n.Line, "unknown node kind %d", int(n.Kind))
	}
}

// tooDeep refuses the node n, which is under more than maxDepth levels.
func tooDeep(n *yaml.Node) error {
	return syntaxAt(n.Line, "nesting or aliases deeper than %d", maxDepth)
}

// spend takes n units from the budget inside an alias, and refuses where fewer
// are left.
func (c *converter) spend(n int) error {
	if c.alias == 0 {
		return nil
	}
	if n > c.left {
		return syntaxAt(c.alias, "aliases expand to more than %d units, the larger of %d for each byte of the document and %d", c.budget, aliasBudget, aliasFloor)
	}
	c.left -= n
	return nil
}

// units is what the node n counts when convert reaches it. A mapping or a list
// counts the keyUnits of each key in it and the 1 of each value in it with its
// own, so a value there comes without its 1.
func units(n *yaml.Node) int {
	switch n.Kind {
	case yaml.ScalarNode:
		return len(n.Value)
	case yaml.SequenceNode:
		return listUnits - 1 + len(n.Content)
	case yaml.MappingNode:
		return mapUnits - 1 + len(n.Content)/2*(keyUnits+1)
	default:
		return 0
	}
}

// scalar is the value of the scalar n by the schema c reads.
func (c *converter) scalar(n *yaml.Node) (any, error) {
	if c.core12 && n.Style&(yaml.DoubleQuotedStyle|yaml.SingleQuotedStyle|yaml.LiteralStyle|yaml.FoldedStyle|yaml.TaggedStyle) == 0 {
		return read12(n.Value, n.Line)
	}
	return scalar(n)
}

// convertSeq converts a sequence node to a list.
func (c *converter) convertSeq(n *yaml.Node, depth int) (any, error) {
	if err := tagIs(n, "!!seq"); err != nil {
		return nil, err
	}
	out := make([]any, 0, len(n.Content))
	for _, child := range n.Content {
		v, err := c.convert(child, depth+1)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, nil
}

// convertMap converts a mapping node to a Map, keeping key order and lines.
func (c *converter) convertMap(n *yaml.Node, depth int) (any, error) {
	if err := tagIs(n, "!!map"); err != nil {
		return nil, err
	}
	m := NewMap(n.Line)
	if pairs := len(n.Content) / 2; pairs > 0 {
		m.keys, m.held = make([]string, 0, pairs), make([]held, 0, pairs)
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		kn, vn := n.Content[i], n.Content[i+1]
		if err := oneWordKey(kn); err != nil {
			return nil, err
		}
		if kn.Tag == "!!merge" {
			return nil, syntaxAt(kn.Line, "merge keys (<<) are not supported; write the keys out")
		}
		k, err := c.key(kn, depth)
		if err != nil {
			return nil, err
		}
		ks, ok := k.(string)
		if !ok {
			return nil, syntaxAt(kn.Line, "a mapping key must be a string, got %s", docWord(Repr(k)))
		}
		v, err := c.convert(vn, depth+1)
		if err != nil {
			return nil, err
		}
		if at := m.at(ks); at >= 0 {
			m.repeats = append(m.repeats, Repeat{Key: ks, First: m.held[at].line, Again: kn.Line})
		}
		m.Set(ks, v, kn.Line)
	}
	return m, nil
}

// oneWordKey refuses the key node kn where it is a mapping or a list, or an
// alias of one. Such a key holds whatever its file wrote there, a secret among
// it, so the refusal names its kind alone, and it is made before anything in the
// key is read, which could be refused by its words.
func oneWordKey(kn *yaml.Node) error {
	switch stoodFor(kn).Kind {
	case yaml.MappingNode:
		return syntaxAt(kn.Line, "a mapping key must be a string, got a mapping, not shown; quote it if it is text")
	case yaml.SequenceNode:
		return syntaxAt(kn.Line, "a mapping key must be a string, got a list, not shown; quote it if it is text")
	default:
		return nil
	}
}

// stoodFor is the node n is an alias of, and n itself where it is none.
func stoodFor(n *yaml.Node) *yaml.Node {
	if n.Kind == yaml.AliasNode {
		return n.Alias
	}
	return n
}

// tagIs refuses a tag on the mapping or list n that is not core, its own
// kind's.
func tagIs(n *yaml.Node, core string) error {
	if n.Style&yaml.TaggedStyle != 0 && n.Tag != core {
		return syntaxAt(n.Line, "tag %s is not supported", docWord(n.Tag))
	}
	return nil
}

// key converts a mapping's key node, a scalar or an alias of one, after its
// length is counted.
func (c *converter) key(kn *yaml.Node, depth int) (any, error) {
	text := c.textKeys && kn.Kind == yaml.ScalarNode && kn.Style&yaml.TaggedStyle == 0
	if kn.Kind == yaml.AliasNode {
		if c.alias == 0 {
			c.alias = kn.Line
			defer func() { c.alias = 0 }()
			if err := c.spend(keyUnits); err != nil {
				return nil, err
			}
		}
		kn, depth = kn.Alias, depth+1
	}
	if err := c.spend(len(kn.Value)); err != nil {
		return nil, err
	}
	if text {
		return kn.Value, nil
	}
	if depth+1 > maxDepth {
		return nil, tooDeep(kn)
	}
	return c.scalar(kn)
}

func scalar(n *yaml.Node) (any, error) {
	quoted := n.Style&(yaml.DoubleQuotedStyle|yaml.SingleQuotedStyle|yaml.LiteralStyle|yaml.FoldedStyle) != 0
	if n.Style&yaml.TaggedStyle != 0 {
		return tagged(n)
	}
	if quoted {
		return n.Value, nil
	}
	return resolve(n.Value, n.Line)
}

// tagged is the value of a scalar with a core tag: its text for !!str, and else
// what the YAML 1.1 tables read, where that is of the tag's kind. A !!float
// takes an integer too, as the float it is.
func tagged(n *yaml.Node) (any, error) {
	switch n.Tag {
	case "!!str":
		return n.Value, nil
	case "!!float":
		// An integer in base 10 or 60 is read as a float is, past int64 too.
		if reInt.MatchString(n.Value) && !strings.HasPrefix(strings.TrimLeft(n.Value, "-+"), "0") {
			return floatAt(n.Value, n.Line)
		}
	case "!!null", "!!bool", "!!int", "!!timestamp":
	default:
		return nil, syntaxAt(n.Line, "tag %s is not supported", docWord(n.Tag))
	}
	v, err := resolve(n.Value, n.Line)
	if err != nil {
		return nil, err
	}
	if i, whole := v.(int64); whole && n.Tag == "!!float" {
		return float64(i), nil
	}
	if coreTag(v) != n.Tag {
		return nil, syntaxAt(n.Line, "the tag %s does not hold what is written under it", docWord(n.Tag))
	}
	return v, nil
}

// coreTag is the core tag of what resolve reads.
func coreTag(v any) string {
	switch v.(type) {
	case nil:
		return "!!null"
	case bool:
		return "!!bool"
	case int64:
		return "!!int"
	case float64:
		return "!!float"
	case Timestamp:
		return "!!timestamp"
	default:
		return "!!str"
	}
}

// couldBeTyped is false where no pattern of resolve or resolve12 can match s,
// by its first byte.
func couldBeTyped(s string) bool {
	return s == "" || strings.IndexByte("~+-.0123456789nNyYtTfFoO", s[0]) >= 0
}

// resolve is a plain scalar's value by the YAML 1.1 tables.
func resolve(s string, line int) (any, error) {
	if !couldBeTyped(s) {
		return s, nil
	}
	switch {
	case reNull.MatchString(s):
		return nil, nil
	case reBool.MatchString(s):
		switch s[0] {
		case 'y', 'Y', 't', 'T':
			return true, nil
		case 'o', 'O':
			return s == "on" || s == "On" || s == "ON", nil
		default:
			return false, nil
		}
	case reInt.MatchString(s):
		v, err := parseInt(s)
		if err != nil {
			return nil, syntaxAt(line, "integer %s: %w", s, err)
		}
		return v, nil
	case reFloat.MatchString(s):
		return floatAt(s, line)
	case reTime.MatchString(s):
		return Timestamp(s), nil
	default:
		return s, nil
	}
}

// parseInt is the integer s. Its sign is read with its digits, since the least
// int64 has no positive of its own.
func parseInt(s string) (int64, error) {
	s = strings.ReplaceAll(s, "_", "")
	sign := ""
	if s[0] == '-' || s[0] == '+' {
		sign, s = s[:1], s[1:]
	}
	var v int64
	var err error
	switch {
	case s == "0":
		return 0, nil
	case strings.HasPrefix(s, "0b"):
		v, err = strconv.ParseInt(sign+s[2:], 2, 64)
	case strings.HasPrefix(s, "0x"):
		v, err = strconv.ParseInt(sign+s[2:], 16, 64)
	case s[0] == '0':
		v, err = strconv.ParseInt(sign+s[1:], 8, 64)
	case strings.Contains(s, ":"):
		v, err = parseBase60(s, sign == "-")
	default:
		v, err = strconv.ParseInt(sign+s, 10, 64)
	}
	if err != nil {
		return 0, fmt.Errorf("parse: %w", err)
	}
	return v, nil
}

// parseBase60 is the integer of the base 60 digits s, split by colons. It
// counts down from 0, as the least int64 is one further from it than the
// greatest.
func parseBase60(s string, negative bool) (int64, error) {
	var v int64
	for part := range strings.SplitSeq(s, ":") {
		d, err := strconv.ParseInt(part, 10, 64)
		if err != nil {
			return 0, fmt.Errorf("sexagesimal part %q: %w", part, err)
		}
		if v < (math.MinInt64+d)/60 {
			return 0, fmt.Errorf("sexagesimal part %q: %w", part, strconv.ErrRange)
		}
		v = v*60 - d
	}
	switch {
	case negative:
		return v, nil
	case v == math.MinInt64:
		return 0, strconv.ErrRange
	}
	return -v, nil
}

// floatAt is the float s at line, and a refusal that names s as it is written
// where float64 cannot hold it or it is a longNumber.
func floatAt(s string, line int) (any, error) {
	v, err := parseFloat(s)
	if err != nil {
		return nil, syntaxAt(line, "float %s: %w", s, err)
	}
	return v, nil
}

// parseFloat is the float s. Its error says what is wrong and none of s, which
// it has changed by then.
func parseFloat(s string) (float64, error) {
	s = strings.ToLower(strings.ReplaceAll(s, "_", ""))
	sign := 1.0
	if s[0] == '-' || s[0] == '+' {
		if s[0] == '-' {
			sign = -1
		}
		s = s[1:]
	}
	switch {
	case s == ".inf":
		return sign * math.Inf(1), nil
	case s == ".nan":
		return math.NaN(), nil
	case strings.Contains(s, ":"):
		v := 0.0
		for part := range strings.SplitSeq(s, ":") {
			d, err := strconv.ParseFloat(part, 64)
			if err != nil {
				return 0, errors.Unwrap(err)
			}
			v = v*60 + d
		}
		if math.IsInf(v, 0) {
			return 0, strconv.ErrRange
		}
		return sign * v, nil
	case longNumber(s):
		return 0, strconv.ErrRange
	default:
		v, err := strconv.ParseFloat(s, 64)
		if err != nil {
			return 0, errors.Unwrap(err)
		}
		return sign * v, nil
	}
}

// fewTagLines refuses text with more than maxTagLines lines that begin with
// %TAG, and text where one of them has more than maxTagLine bytes, its line end
// not counted. One inside a text in quotes counts too.
func fewTagLines(text string) error {
	found := 0
	for n, line := range numbered(text) {
		if !strings.HasPrefix(line, "%TAG") {
			continue
		}
		if found++; found > maxTagLines {
			return syntaxAt(n, "more than %d lines begin with %%TAG; write each tag out where it is used", maxTagLines)
		}
		if len(line) > maxTagLine {
			return syntaxAt(n, "a line that begins with %%TAG has more than %d bytes; write each tag out where it is used", maxTagLine)
		}
	}
	return nil
}

// utf8Only refuses data that is not UTF-8 (UTF-16 or UTF-32 by a byte order
// mark or by its NUL bytes, or any other bytes that are not UTF-8 text) and a
// byte order mark anywhere but at the start. So the text a caller holds beside
// the nodes is, by line and column, the text the parser read.
func utf8Only(data []byte) error {
	text := string(data)
	switch {
	case strings.HasPrefix(text, "\xFE\xFF"), strings.HasPrefix(text, "\xFF\xFE"), strings.HasPrefix(text, "\x00\x00\xFE\xFF"):
		return syntax("the document is UTF-16 or UTF-32; write it as UTF-8")
	case strings.IndexByte(text, 0) >= 0:
		return syntax("the document holds a NUL byte, so it is not UTF-8 text; write it as UTF-8")
	case strings.ToValidUTF8(text, "") != text:
		return syntax("the document is not valid UTF-8; write it as UTF-8")
	}
	if strings.LastIndex(text, byteOrderMark) > 0 {
		return syntax("a byte order mark is allowed once, at the start of the document; remove the other")
	}
	return nil
}
