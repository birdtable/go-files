package ordered

import (
	"errors"
	"math"
	"math/big"
	"regexp"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"
)

// The YAML 1.2 core schema (1.2.2, 10.3.2), the other reading of a plain
// scalar than the 1.1 tables above. The two part on "yes", "010", "0o10",
// "1_000", "0b11", "1e3" and a date, so a value a 1.1 loader read one way and
// a 1.2 loader reads another is a place two tools disagree.
var (
	re12Bool  = regexp.MustCompile(`^(?:true|True|TRUE|false|False|FALSE)$`)
	re12Int   = regexp.MustCompile(`^[-+]?[0-9]+$`)
	re12Oct   = regexp.MustCompile(`^0o[0-7]+$`)
	re12Hex   = regexp.MustCompile(`^0x[0-9a-fA-F]+$`)
	re12Float = regexp.MustCompile(`^[-+]?(?:\.[0-9]+|[0-9]+(?:\.[0-9]*)?)(?:[eE][-+]?[0-9]+)?$`)
	re12Inf   = regexp.MustCompile(`^[-+]?\.(?:inf|Inf|INF)$`)
	re12NaN   = regexp.MustCompile(`^\.(?:nan|NaN|NAN)$`)
)

// Scalar is one scalar of a document, with the two readings a loader may give
// it. Text is the scalar as written, with quotes and escapes resolved; Line is
// where it starts. Key is a mapping key. Plain is a scalar written with no
// quotes and not as a literal or folded block: the only kind a loader resolves
// to something other than its text. Tag is "!" for a scalar written with the
// non-specific tag, and empty for the rest. ParseStrict refuses every other
// explicit tag, so ParseStrictScalars never gives one; it reads a "! yes" as it
// reads a "yes", because the parser it stands on drops that tag from the node,
// and ParseStrictScalars finds it in the source.
//
// Read11 is the value ParseStrict reads, by the YAML 1.1 tables: nil, bool,
// int64, float64, Timestamp or string. Read12 is the value of the YAML 1.2
// core schema: nil, bool, int64, float64 or string, where an integer too large
// for int64 is the float nearest to it and a date is its text. A number too
// large for float64 or too long for ParseStrict12 is an infinity in Read12, as
// 1e999 is, though ParseStrict12 refuses it: ParseStrict is the gate here, and
// to YAML 1.1 1e999 is text. A quoted or block scalar reads as its text under
// both, and so does one tagged "!", which YAML 1.2 reads as a string whatever
// it spells; its Read11 is still what ParseStrict gives. NaN is not equal to
// itself, so a comparison of the two readings with == fails closed on .nan.
type Scalar struct {
	Text   string
	Line   int
	Key    bool
	Plain  bool
	Tag    string
	Read11 any
	Read12 any
}

// ParseStrictScalars is ParseStrict's value and, from the same decode, every
// scalar of the document, keys and values, in the order they are written, each
// with its two readings. ParseStrict is its gate: what that refuses is refused
// here with the same error, so no scalar comes of an alias, a tag but "!", a key
// written twice or a second document. The scalars are nil where the value is, as
// for an empty document, and both are nil beside an error.
func ParseStrictScalars(data []byte) (any, []Scalar, error) {
	n, err := decodeOne(data)
	if n == nil || err != nil {
		return nil, nil, err
	}
	if err := plain(n, 0, false); err != nil {
		return nil, nil, err
	}
	v, err := (&converter{}).convert(n, 0)
	if v == nil || err != nil {
		return nil, nil, err
	}
	w := scalarWalk{lines: sourceLines(string(data))}
	if err := w.walk(n, false); err != nil {
		return nil, nil, err
	}
	return v, w.out, nil
}

// scalarWalk collects the scalars below a node, in the order they are written.
// lines is the source, as sourceLines gives it, and last the scalar before.
type scalarWalk struct {
	lines [][]rune
	out   []Scalar
	last  *yaml.Node
}

// walk appends the scalars below n. A node of a mapping at an even place is a
// key.
func (w *scalarWalk) walk(n *yaml.Node, key bool) error {
	switch n.Kind {
	case yaml.ScalarNode:
		return w.scalar(n, key)
	case yaml.MappingNode:
		for i, c := range n.Content {
			if err := w.walk(c, i%2 == 0); err != nil {
				return err
			}
		}
	case yaml.AliasNode:
		return nil // ParseStrict has refused every alias
	case yaml.SequenceNode, yaml.DocumentNode:
		for _, c := range n.Content {
			if err := w.walk(c, false); err != nil {
				return err
			}
		}
	}
	return nil
}

// scalar appends the scalar n.
func (w *scalarWalk) scalar(n *yaml.Node, key bool) error {
	r11, err := scalar(n)
	if err != nil {
		return err
	}
	plain := n.Style&(yaml.DoubleQuotedStyle|yaml.SingleQuotedStyle|yaml.LiteralStyle|yaml.FoldedStyle) == 0
	tag := ""
	if n.Style&yaml.TaggedStyle != 0 {
		tag = n.Tag
	} else if w.bareTag(n) {
		tag = "!"
	}
	if w.last != nil && w.last.Line == n.Line && w.last.Column == n.Column {
		// The one before is a value left out, as after "? a", which the parser
		// puts where the next key starts: a tag there is the key's.
		leftOut := &w.out[len(w.out)-1]
		leftOut.Tag, leftOut.Read12 = "", nil
	}
	w.last = n
	var r12 any = n.Value
	if plain && tag == "" {
		r12 = resolve12(n.Value)
	}
	w.out = append(w.out, Scalar{Text: n.Value, Line: n.Line, Key: key, Plain: plain, Tag: tag, Read11: r11, Read12: r12})
	return nil
}

// bareTag is whether the source at n's position is a "!". The parser keeps a
// scalar's position from its tag on, and nothing else of a tag that is "!"
// alone. No scalar starts with that character, and an anchor, which may stand
// before a tag, is refused before this is asked. A value left out at the end of
// the text lies past its last line.
func (w *scalarWalk) bareTag(n *yaml.Node) bool {
	if n.Line > len(w.lines) {
		return false
	}
	line := w.lines[n.Line-1]
	return n.Column <= len(line) && line[n.Column-1] == '!'
}

// read12 is resolve12 of the plain scalar s at line, and a refusal where s is a
// number float64 cannot hold or a longNumber.
func read12(s string, line int) (any, error) {
	v := resolve12(s)
	if f, isFloat := v.(float64); isFloat && math.IsInf(f, 0) && !re12Inf.MatchString(s) {
		return nil, syntaxAt(line, "float %s: %w", s, strconv.ErrRange)
	}
	return v, nil
}

// resolve12 is a plain scalar's value by the YAML 1.2 core schema, an infinity
// for a number float64 cannot hold or a longNumber.
func resolve12(s string) any {
	if !couldBeTyped(s) {
		return s
	}
	switch {
	case reNull.MatchString(s):
		return nil
	case re12Bool.MatchString(s):
		return s[0] == 't' || s[0] == 'T'
	case re12Int.MatchString(s):
		return integer12(s, 10)
	case re12Oct.MatchString(s):
		return integer12(s[2:], 8)
	case re12Hex.MatchString(s):
		return integer12(s[2:], 16)
	case re12Inf.MatchString(s):
		if s[0] == '-' {
			return math.Inf(-1)
		}
		return math.Inf(1)
	case re12NaN.MatchString(s):
		return math.NaN()
	case re12Float.MatchString(s):
		return float12(s)
	default:
		return s
	}
}

// float12 is the number s as a float, an infinity with its sign where it is a
// longNumber.
func float12(s string) any {
	if longNumber(s) {
		if s[0] == '-' {
			return math.Inf(-1)
		}
		return math.Inf(1)
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil && !errors.Is(err, strconv.ErrRange) {
		return s
	}
	return f
}

// maxWhole is the most digits a number may have before its point, or before its
// exponent where it has no point, and maxExponent the most its exponent may
// have after a plus or no sign.
const (
	maxWhole    = 800
	maxExponent = 5
)

// longNumber is whether the number s, in base 10 and with no underscore, has more
// than maxWhole digits before its point, or is other than zero and has more than
// maxExponent in an exponent with no minus. Signs and the zeros either starts
// with are not counted, and digits after the point have no limit.
func longNumber(s string) bool {
	digits, exponent, _ := strings.Cut(strings.ToLower(s), "e")
	whole, _, _ := strings.Cut(digits, ".")
	if len(strings.TrimLeft(whole, "+-0")) > maxWhole {
		return true
	}
	zero := strings.Trim(digits, "+-.0") == ""
	return !zero && len(strings.TrimLeft(exponent, "+0")) > maxExponent && exponent[0] != '-'
}

// mostDigits is more digits than any number float64 holds has in base 8 or 16.
const mostDigits = 400

// integer12 is digits in base as an int64, or the float nearest to it when it
// does not fit.
func integer12(digits string, base int) any {
	if v, err := strconv.ParseInt(digits, base, 64); err == nil {
		return v
	}
	if base == 10 {
		if f, err := strconv.ParseFloat(digits, 64); err == nil || errors.Is(err, strconv.ErrRange) {
			return f
		}
		return digits
	}
	digits = strings.TrimLeft(digits, "0")
	if len(digits) > mostDigits {
		return math.Inf(1)
	}
	var n big.Int
	n.SetString(digits, base) // the patterns let only digits of base through
	f, _ := n.Float64()
	return f
}
