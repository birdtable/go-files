// Package canon writes a JSON value in one form, so that the same value gives the same bytes on every
// run and every machine, and reads JSON written by anyone, refusing what two readers could read two
// ways. A program that signs, hashes or compares a document does it over those bytes.
//
// The form is RFC 8785's, the JSON Canonicalization Scheme: keys in the order of their UTF-16 code
// units, numbers as ECMAScript writes a binary64, strings with the least escaping, and no white
// space. canon writes none of those bytes itself: it checks a value against its limits and hands it
// to Value.Canonicalize of encoding/json/jsontext, the standard library's implementation of the RFC,
// so any other implementation of it gives the same bytes.
//
// A value is built from the closed set of types below. canon adds nothing to it: it reads no clock,
// so a date in a document is a member the caller set.
package canon

// MaxDepth is the most arrays and objects one value may nest, counting the
// outermost. The encoder and Decode refuse a deeper value with TooDeep, so a
// value that holds itself ends in a refusal and hostile input in a bounded
// stack.
const MaxDepth = 512

// MaxSafe is the largest whole number a binary64 holds with every whole
// number below it, 2^53 - 1. RFC 8785 reads every number as a binary64, so a
// reader could round a whole number past it. The encoder refuses a number past
// it, and Decode one whose nearest binary64 is, with TooLarge. So Decode
// refuses 9007199254740992, and reads 9007199254740991.4 as MaxSafe, the
// binary64 nearest to it.
const MaxSafe = 1<<53 - 1

// Value is one JSON value: Null, Bool, Int, Float, String, Array or Object.
// The set is closed: a type that embeds one of them and a pointer to one
// satisfy Value too, and the encoder refuses both with Misuse. A nil Value is
// not a value. The encoder refuses it with NilValue, so a field with no value
// is left out of its Object, and a JSON null is Null{}.
type Value interface{ canonValue() }

// Null is JSON null, written null.
type Null struct{}

// Bool is JSON true or false.
type Bool bool

// Int is a whole number from -MaxSafe to MaxSafe, written in decimal with a
// leading minus when it is negative and with no plus, no leading zero and no
// point. One past either end is refused with TooLarge.
type Int int64

// Float is a finite binary64 number from -MaxSafe to MaxSafe, written as RFC
// 8785 writes it: the shortest decimal that reads back to the same float, with
// an exponent below 1e-6 (1.5e-7) and with neither point nor exponent when it
// is whole (Float(1) is 1, as Int(1) is). Negative zero is written 0. NaN and
// the infinities are refused with NotFinite, and a magnitude past MaxSafe with
// TooLarge. Since a whole Float and its Int have one encoding, Decode reads a
// whole number back as an Int.
type Float float64

// String is text, which must be valid UTF-8; the encoder refuses other bytes
// with BadUTF8. canon keeps a string's code points as they are and does not
// normalise Unicode, as RFC 8785 does not, so a composed and a decomposed
// accent are two strings with two encodings.
type String string

// Array is a list of values, written in its own order. A nil Array is written
// as [], as an empty one is.
type Array []Value

// Object is a set of members keyed by name, written in the order Compare
// gives the keys, which is RFC 8785's order of UTF-16 code units. The order
// the map was built or ranged in never reaches the bytes. A nil Object is
// written as {}, as an empty one is.
type Object map[string]Value

func (Null) canonValue()   {}
func (Bool) canonValue()   {}
func (Int) canonValue()    {}
func (Float) canonValue()  {}
func (String) canonValue() {}
func (Array) canonValue()  {}
func (Object) canonValue() {}
