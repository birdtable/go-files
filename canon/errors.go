package canon

import (
	"strconv"
	"unicode/utf8"
)

// Kind says why canon refused a value, an input or a call. The set is
// closed: the constants below, each with the word String returns. A caller
// that turns a refusal into a word of its own switches on Kind, never on the
// text of an Error.
type Kind int

// The kinds of refusal.
const (
	// BadSyntax is input that is not one JSON value with only white space
	// around it.
	BadSyntax Kind = iota + 1
	// BadUTF8 is a string that is not valid UTF-8, or an escape that names
	// half of a surrogate pair.
	BadUTF8
	// DuplicateKey is an object that names one key twice.
	DuplicateKey
	// TooLarge is a number other than zero with an exponent of more than five
	// digits, leading zeros aside, and no minus before them; and, of those
	// whose exponent has no more than five, one written with more than 800
	// digits before its point, and one whose nearest binary64 is past MaxSafe,
	// one too large for any binary64 included.
	TooLarge
	// NotFinite is a Float that is NaN or an infinity, which JSON cannot
	// write.
	NotFinite
	// Underflow is a number other than zero with an exponent of more than five
	// digits, leading zeros aside, after a minus; or one other than zero whose
	// nearest binary64 is 0, unless it is TooLarge for its digits or exponent.
	Underflow
	// TooDeep is a value that nests deeper than MaxDepth.
	TooDeep
	// NilValue is a nil Value where a value was due.
	NilValue
	// Misuse is a value outside canon's set, or a layout that is not one of
	// the three.
	Misuse
	// DuplicateID is two elements SortByID found with one id.
	DuplicateID
)

// String is the kind's word, as an Error's text starts.
func (k Kind) String() string {
	switch k {
	case BadSyntax:
		return "bad syntax"
	case BadUTF8:
		return "bad utf-8"
	case DuplicateKey:
		return "duplicate key"
	case TooLarge:
		return "number too large"
	case NotFinite:
		return "number not finite"
	case Underflow:
		return "number underflows"
	case TooDeep:
		return "too deep"
	case NilValue:
		return "nil value"
	case Misuse:
		return "misuse"
	case DuplicateID:
		return "duplicate id"
	default:
		return "kind " + strconv.Itoa(int(k))
	}
}

// Error is one refusal. canon returns it as *Error from every function and
// method that can refuse; errors.As finds it.
type Error struct {
	// Kind is why: one of the Kind constants.
	Kind Kind
	// Offset is the byte offset into the input where Decode stopped,
	// and -1 for a refusal of the encoder or of SortByID.
	Offset int
	// Path is the JSON Pointer (RFC 6901) of the refused place inside the
	// value being encoded, "" for the top or for a refusal of Decode or
	// SortByID.
	Path string
	// Detail is display only: what was found, for a person to read. It quotes
	// at most 64 bytes of a key, a string, an id or a number, and "..." stands
	// for the rest.
	Detail string
}

// clip is s to quote in a Detail: its first 64 bytes at most, cut between two
// characters, and "..." where there is more. A character that lies across the
// 64th byte's end starts in one of the three bytes before it, so where none of
// them starts one, the cut at 64 is in no character.
func clip(s string) (start, more string) {
	if len(s) <= 64 {
		return s, ""
	}
	for n := 64; n > 64-utf8.UTFMax; n-- {
		if utf8.RuneStart(s[n]) {
			return s[:n], "..."
		}
	}
	return s[:64], "..."
}

// twice is the Detail for a key or an id that stands twice.
func twice(s string) string {
	start, more := clip(s)
	return strconv.Quote(start) + more + " twice"
}

// Error is the refusal in one line: the kind's word, where, and the detail.
func (e *Error) Error() string {
	s := "canon: " + e.Kind.String()
	switch {
	case e.Offset >= 0:
		s += " at byte " + strconv.Itoa(e.Offset)
	case e.Path != "":
		s += " at " + strconv.Quote(e.Path)
	}
	if e.Detail != "" {
		s += ": " + e.Detail
	}
	return s
}
