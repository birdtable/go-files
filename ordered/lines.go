package ordered

import (
	"iter"
	"strings"
)

// byteOrderMark is U+FEFF, which may stand once at the start of a document. The
// parser takes it for no part of the first line, whose column 1 comes after it.
const byteOrderMark = "\uFEFF"

// lineEnd is how many bytes the line end that text starts with has, 0 where it
// starts with none. A line ends where YAML 1.1 ends one: at \r\n, \n and a lone
// \r, and at NEL (U+0085), LS (U+2028) and PS (U+2029).
func lineEnd(text string) int {
	if text == "" {
		return 0
	}
	switch text[0] {
	case '\n':
		return 1
	case '\r':
		if strings.HasPrefix(text, "\r\n") {
			return 2
		}
		return 1
	case "\u0085"[0], "\u2028"[0]: // LS and PS start with the same byte
		for _, end := range []string{"\u0085", "\u2028", "\u2029"} {
			if strings.HasPrefix(text, end) {
				return len(end)
			}
		}
	}
	return 0
}

// numbered is each line of text without its end, by its number from 1. Text that
// ends in a line end has an empty line after it.
func numbered(text string) iter.Seq2[int, string] {
	return func(yield func(int, string) bool) {
		n, start := 1, 0
		for i := 0; i < len(text); {
			end := lineEnd(text[i:])
			if end == 0 {
				i++
				continue
			}
			if !yield(n, text[start:i]) {
				return
			}
			i += end
			n, start = n+1, i
		}
		yield(n, text[start:])
	}
}

// sourceLines is text by line and then by character, so that a node at line l
// and column c starts at sourceLines(text)[l-1][c-1]. A byte order mark at the
// start is left out.
func sourceLines(text string) [][]rune {
	var out [][]rune
	for _, line := range numbered(strings.TrimPrefix(text, byteOrderMark)) {
		out = append(out, []rune(line))
	}
	return out
}
