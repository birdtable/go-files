package ordered

import (
	"strconv"
	"strings"
)

// PointerOf is the JSON pointer (RFC 6901) of keys, the outermost first, with
// ~ and / in a key written as ~0 and ~1. No key is the whole document.
func PointerOf(keys ...string) string {
	escape := strings.NewReplacer("~", "~0", "/", "~1")
	var b strings.Builder
	for _, key := range keys {
		b.WriteByte('/')
		b.WriteString(escape.Replace(key))
	}
	return b.String()
}

// Pointer walks a JSON pointer (RFC 6901) over a parsed document, a value
// ParseStrict or ParseYAML answers: the value p points at, and whether there
// is one. The empty pointer is the whole document; an index into a list is a
// whole number written as itself, with no zero before it.
func Pointer(v any, p string) (any, bool) {
	if p == "" {
		return v, true
	}
	if !strings.HasPrefix(p, "/") {
		return nil, false
	}
	for step := range strings.SplitSeq(p[1:], "/") {
		step = strings.ReplaceAll(strings.ReplaceAll(step, "~1", "/"), "~0", "~")
		switch c := v.(type) {
		case *Map:
			next, ok := c.Get(step)
			if !ok {
				return nil, false
			}
			v = next
		case []any:
			i, err := strconv.Atoi(step)
			if err != nil || i < 0 || i >= len(c) || strconv.Itoa(i) != step {
				return nil, false
			}
			v = c[i]
		default:
			return nil, false
		}
	}
	return v, true
}
