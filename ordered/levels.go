package ordered

import (
	"strings"
	"unicode/utf8"
)

// fewLevels refuses text where a value lies under more than maxDepth open
// mappings and lists, and text with a "?" in a list and no key between it and the
// list's "]". It is asked before the parse, and it stops at the first of them.
func fewLevels(text string) error {
	l := newLevels(text)
	for l.deepest <= maxDepth {
		if !l.next() {
			if l.keyless > 0 {
				return syntaxAt(l.keyless, "a \"?\" in a list has no key after it; write the key, or leave the \"?\" out")
			}
			return nil
		}
	}
	return syntaxAt(l.deepestAt, "nesting deeper than %d", maxDepth)
}

// levels goes through a document token by token as the parser under this package
// does, and keeps only what says how deep each value lies: the root at 0, and
// what a mapping or a list holds one below it. Where the parser is sure to
// refuse a token, levels stops there or goes on with any count, since no reader
// answers such a document. It stops as well at the "]" after a "?" with no key,
// which fewLevels refuses.
type levels struct {
	text      string // what is left to read
	line, col int    // where text starts: the line from 1, the column from 0 and in characters
	blocks    []block
	flows     []flow // the first is no bracket, but what is outside all of them
	open      int    // the mappings and lists open here
	deepest   int    // the most levels a value lies under so far
	deepestAt int    // the line it is on
	asked     int    // the line of the last token where that is a "?", else 0
	keyless   int    // the line of the "?" that a list ends after, 0 for none
}

// block is an open mapping or list written by its indentation. A list may stand
// at its mapping's own column.
type block struct {
	col  int
	list bool
}

// flow is an open "[" or "{".
type flow struct {
	list    bool
	pair    bool // in a list, a key and its value with no braces: a mapping of one pair
	outside int  // the levels open where it starts
	deepest int  // the most levels a value in it lies under
	key     simpleKey
}

// simpleKey is where a value starts that is a key if a ":" follows on its line,
// line 0 for none. Its mapping starts before it, so all in it lies one level
// deeper than it was counted. The parser refuses a key past 1,024 characters,
// and this does not count them.
type simpleKey struct {
	line, col int
	deepest   int // the most levels a value in it lies under, before the ":"
}

func newLevels(text string) *levels {
	return &levels{text: text, line: 1, flows: make([]flow, 1)}
}

// next passes one token, and is false at the end and where the parser refuses
// what stands there.
func (l *levels) next() bool {
	l.toToken()
	c := l.at(0)
	asked := l.asked
	l.asked = 0
	if l.col == 0 && (c == '%' || l.marker()) {
		l.document()
		return true
	}
	if l.inFlow() {
		switch {
		case c == ']' && asked > 0 && l.flow().list:
			l.keyless = asked
			return false
		case c == ',' || c == ']' || c == '}':
			l.endEntry(c)
			return true
		case c == '-' && l.blank(1) || c == '|' || c == '>':
			return false
		}
	} else {
		l.closeBlocks(c == '-' && l.blank(1))
	}
	switch c {
	case 0, ',', ']', '}', '%', '@', '`':
		return false
	case '-', '?', ':':
		if l.blank(1) || c != '-' && l.inFlow() {
			l.indicator(c)
			return true
		}
	}
	l.value(c)
	return true
}

// toToken passes blanks, line ends and comments.
func (l *levels) toToken() {
	for {
		switch l.at(0) {
		case ' ', '\t', '\n':
			l.skip()
		case '#':
			l.restOfLine()
		default:
			return
		}
	}
}

// document passes a directive's line or a document's marker, which close every
// level.
func (l *levels) document() {
	l.blocks, l.flows, l.open = nil, make([]flow, 1), 0
	if l.at(0) == '%' {
		l.restOfLine()
		return
	}
	for range len("---") {
		l.skip()
	}
}

// endEntry passes the c in a bracket that ends an entry, and for "]" and "}" the
// bracket with it. A bracket may be a key itself, so how deep it went counts for
// the one it is in.
func (l *levels) endEntry(c rune) {
	f := l.flow()
	if c == ',' {
		if f.pair {
			f.pair = false
			l.open--
		}
		f.key = simpleKey{}
	} else {
		l.open = f.outside
		l.flows = l.flows[:len(l.flows)-1]
		l.reach(f.deepest)
	}
	l.skip()
}

// indicator passes the c that says what follows: "-" an entry of a list, "?" a
// key and ":" a value. Each opens its list or mapping where that is not open.
func (l *levels) indicator(c rune) {
	f := l.flow()
	col, deepest := l.col, l.open
	if c == ':' && f.key.line == l.line {
		col, deepest = f.key.col, f.key.deepest
	}
	if l.enter(col, c == '-') {
		deepest++
	}
	l.reach(deepest)
	f.key = simpleKey{}
	if c == '?' {
		l.asked = l.line
	}
	l.skip()
}

// enter opens a list, or else a mapping, whose entries are at col, and is false
// where the one open there already takes the entry.
func (l *levels) enter(col int, list bool) bool {
	if l.inFlow() {
		f := l.flow()
		if !f.list || f.pair {
			return false
		}
		f.pair = true
	} else {
		if n := len(l.blocks); n > 0 {
			top := l.blocks[n-1]
			if top.col > col || top.col == col && (top.list || !list) {
				return false
			}
		}
		l.blocks = append(l.blocks, block{col: col, list: list})
	}
	l.open++
	return true
}

// closeBlocks closes each block that the token here is not in: one further in
// than its column, and a list at its column where the token is no entry.
func (l *levels) closeBlocks(entry bool) {
	for n := len(l.blocks); n > 0; n-- {
		top := l.blocks[n-1]
		if top.col < l.col || top.col == l.col && (entry || !top.list) {
			return
		}
		l.blocks = l.blocks[:n-1]
		l.open--
	}
}

// value passes the token that starts with c: a bracket, whose content follows,
// a text, or the name before a value. A bracket, a dash or a colon inside a text
// or a name opens nothing.
func (l *levels) value(c rune) {
	f := l.flow()
	if f.key.line != l.line {
		f.key = simpleKey{line: l.line, col: l.col, deepest: l.open}
	}
	l.reach(l.open)
	switch c {
	case '[', '{':
		l.flows = append(l.flows, flow{list: c == '[', outside: l.open})
		l.open++
		l.skip()
	case '&', '*':
		l.skip()
		for l.named() {
			l.skip()
		}
	case '!':
		for !l.blank(0) {
			l.skip()
		}
	case '\'', '"':
		l.quoted(c)
	case '|', '>':
		l.blockText()
	default:
		l.plainText()
	}
}

// quoted passes a text in quotes. A quote that is part of the text is written
// twice in single quotes, and after a backslash in double ones.
func (l *levels) quoted(quote rune) {
	l.skip()
	for c := l.at(0); c != 0; c = l.at(0) {
		l.skip()
		switch {
		case c == '\\' && quote == '"', c == '\'' && quote == '\'' && l.at(0) == '\'':
			l.skip()
		case c == quote:
			return
		}
	}
}

// blockText passes a literal or folded text: its first line, and each line after
// it that is blank or starts at the text's own column. That column is the
// block's and the digit of the first line, or else the furthest one the lines go
// to up to the first with a character that is no space.
func (l *levels) blockText() {
	col, spaces := 0, 0
	l.skip()
	for range 2 {
		c := l.at(0)
		if c >= '1' && c <= '9' {
			col = max(l.indent(), 0) + int(c-'0')
		} else if c != '+' && c != '-' {
			break
		}
		l.skip()
	}
	l.restOfLine()
	for {
		l.skip()
		for l.at(0) == ' ' && (col == 0 || l.col < col) {
			l.skip()
		}
		spaces = max(spaces, l.col)
		if l.at(0) == '\n' {
			continue
		}
		if col == 0 {
			col = max(spaces, l.indent()+1, 1)
		}
		if l.col != col || l.at(0) == 0 {
			return
		}
		l.restOfLine()
	}
}

// plainText passes a text with no quotes, which goes on over the lines further
// in than the block it is in, whatever they start with.
func (l *levels) plainText() {
	for !l.marker() && l.at(0) != '#' {
		for !l.blank(0) && !l.endsPlain() {
			l.skip()
		}
		if l.at(0) == 0 || !l.blank(0) {
			return
		}
		for l.at(0) != 0 && l.blank(0) {
			l.skip()
		}
		if !l.inFlow() && l.col <= l.indent() {
			return
		}
	}
}

// endsPlain is whether the character here, no blank, ends a plain text.
func (l *levels) endsPlain() bool {
	switch l.at(0) {
	case ':':
		return l.blank(1)
	case ',', '?', '[', ']', '{', '}':
		return l.inFlow()
	default:
		return false
	}
}

// reach counts a value that lies under depth levels.
func (l *levels) reach(depth int) {
	f := l.flow()
	f.deepest = max(f.deepest, depth)
	f.key.deepest = max(f.key.deepest, depth)
	if depth > l.deepest {
		l.deepest, l.deepestAt = depth, l.line
	}
}

// flow is the innermost open bracket.
func (l *levels) flow() *flow { return &l.flows[len(l.flows)-1] }

func (l *levels) inFlow() bool { return len(l.flows) > 1 }

// indent is the column of the innermost block, -1 outside every one.
func (l *levels) indent() int {
	if len(l.blocks) == 0 {
		return -1
	}
	return l.blocks[len(l.blocks)-1].col
}

// marker is whether a "---" or "..." that parts two documents is here.
func (l *levels) marker() bool {
	return l.col == 0 && (strings.HasPrefix(l.text, "---") || strings.HasPrefix(l.text, "...")) && l.blank(3)
}

// named is whether the character here may stand in an anchor's name.
func (l *levels) named() bool {
	c := l.at(0)
	return c >= '0' && c <= '9' || c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c == '_' || c == '-'
}

// blank is whether a space, a tab, a line end or the end of the text is i bytes
// on.
func (l *levels) blank(i int) bool {
	switch l.at(i) {
	case ' ', '\t', '\n', 0:
		return true
	default:
		return false
	}
}

// at is the character i bytes on, "\n" for a line end of any kind and 0 past the
// end.
func (l *levels) at(i int) rune {
	if i >= len(l.text) {
		return 0
	}
	if lineEnd(l.text[i:]) > 0 {
		return '\n'
	}
	c, _ := utf8.DecodeRuneInString(l.text[i:])
	return c
}

// skip passes one character, or one line end.
func (l *levels) skip() {
	if n := lineEnd(l.text); n > 0 {
		l.text = l.text[n:]
		l.line, l.col = l.line+1, 0
		return
	}
	if l.text != "" {
		_, n := utf8.DecodeRuneInString(l.text)
		l.text = l.text[n:]
		l.col++
	}
}

// restOfLine passes what is left of the line, and not its end.
func (l *levels) restOfLine() {
	for l.at(0) != '\n' && l.at(0) != 0 {
		l.skip()
	}
}
