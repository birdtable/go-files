package jsonl

import (
	"bytes"
	"encoding/json/jsontext"
	"strconv"
)

const (
	// maxWhole is the most digits a number with a point or an exponent may have before its point, or
	// before its exponent where it has no point. The largest float64 has 309, so a number in range
	// needs more only where its exponent takes them away again. Digits after the point have no limit.
	maxWhole = 800
	// maxExponent is the most digits an exponent may have, leading zeros aside. The largest float64
	// has three, so a number in range needs more only when it is written with some 100,000 digits.
	maxExponent = 5
	// plainLength and plainExponent bound a number that is in range by its length alone: with no
	// more bytes and no more digits in its exponent than these it lies between 1e-298 and 1e298, or
	// is zero.
	plainLength   = 200
	plainExponent = 2
)

// tooLong answers whether num, a JSON number with a point or an exponent, has more than maxWhole
// digits before them, or is not zero and has an exponent of more than maxExponent digits. It is
// false for a whole number written with neither.
func tooLong(num []byte) bool {
	end := bytes.IndexAny(num, ".eE")
	if end < 0 {
		return false
	}
	if len(bytes.TrimPrefix(num[:end], []byte("-"))) > maxWhole {
		return true
	}
	digits, exponent := parts(num)
	return len(exponent) > maxExponent && !zero(digits)
}

// notHeld answers whether num, a JSON number with a point or an exponent, is tooLong, is past the
// largest float64, or is not zero and has 0 for its nearest float64. It is false for a whole number
// written with neither.
func notHeld(num []byte) bool {
	if tooLong(num) {
		return true
	}
	digits, exponent := parts(num)
	if len(num) <= plainLength && len(exponent) <= plainExponent || !bytes.ContainsAny(num, ".eE") {
		return false
	}
	f, err := strconv.ParseFloat(string(num), 64)
	return err != nil || f == 0 && !zero(digits)
}

// parts answers the bytes of num, a JSON number, before its exponent, and the exponent's digits
// without its sign and its leading zeros.
func parts(num []byte) (digits, exponent []byte) {
	i := bytes.IndexAny(num, "eE")
	if i < 0 {
		return num, nil
	}
	return num[:i], bytes.TrimLeft(num[i+1:], "+-0")
}

// zero answers whether digits, a JSON number's bytes before its exponent, are zero's.
func zero(digits []byte) bool { return !bytes.ContainsAny(digits, "123456789") }

// holds answers whether b, valid JSON, holds a number that refused answers true for. It is one pass
// over b's bytes.
func holds(b []byte, refused func(num []byte) bool) bool {
	for i := 0; i < len(b); i++ {
		switch c := b[i]; {
		case c == '"':
			for i++; i < len(b) && b[i] != '"'; i++ {
				if b[i] == '\\' {
					i++
				}
			}
		case c == '-' || c >= '0' && c <= '9':
			start := i
			for i+1 < len(b) && inNumber(b[i+1]) {
				i++
			}
			if refused(b[start : i+1]) {
				return true
			}
		}
	}
	return false
}

// inNumber answers whether c is a byte a JSON number can hold.
func inNumber(c byte) bool {
	return c >= '0' && c <= '9' || c == '.' || c == 'e' || c == 'E' || c == '+' || c == '-'
}

// holder answers the names on the way to the first number of b, valid JSON, that refused answers
// true for.
func holder(b []byte, refused func(num []byte) bool) []string {
	dec := jsontext.NewDecoder(bytes.NewReader(b))
	for {
		tok, err := dec.ReadToken()
		if err != nil {
			return nil
		}
		if tok.Kind() == '0' && refused([]byte(tok.String())) {
			return names(b, dec.StackPointer(), 1)
		}
	}
}
