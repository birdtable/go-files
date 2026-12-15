// Package jsonmerge merges a project's JSON into a preset's, as a pure function over bytes: objects
// merge member by member and the project wins, a list the caller names merges element by element
// on a member it names, and the preset's member order is kept. It reads no file and imports the
// standard library alone.
//
// Built on encoding/json/jsontext, which reads both inputs token by token in their own order and
// refuses a duplicate member name and invalid UTF-8. It adds the merge, the keyed list and the
// refusals a hand-edited file needs, each naming the place by its RFC 6901 pointer. The program
// configures which lists are keyed and by which member, and reads and writes the files itself.
package jsonmerge

import (
	"bytes"
	"encoding/json/jsontext"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
)

// The refusals of Merge, each reached through an *Error by errors.Is.
var (
	// ErrDuplicateName is the answer when one object of an input holds a member name twice. It is
	// jsontext's own value, so errors.Is matches either name.
	ErrDuplicateName = jsontext.ErrDuplicateName
	// ErrNotOneValue is the answer when an input is empty or holds more than one JSON value.
	ErrNotOneValue = errors.New("the input is not one JSON value")
	// ErrNotList is the answer when listKeys names a list where an input holds an object or a
	// scalar.
	ErrNotList = errors.New("listKeys names a list where the input holds another kind")
	// ErrNoKey is the answer when an element of a keyed list is not an object whose key member is
	// a string.
	ErrNoKey = errors.New("an element of a keyed list has no string for its key")
	// ErrDuplicateKey is the answer when two elements of one keyed list have the same key.
	ErrDuplicateKey = errors.New("two elements of a keyed list have the same key")
	// ErrKindClash is the answer when the preset and the project hold an object or a list at one
	// place and the other holds a value of another kind there.
	ErrKindClash = errors.New("the preset and the project hold values of different kinds")
)

// An Error is a refusal of Merge: the input it is in and the place, as an RFC 6901 pointer into
// that input. A clash between the inputs has an Input of "" and a Pointer into the preset.
type Error struct {
	Input   string // "preset", "project", or "" for a clash between the two
	Pointer string // "" for the whole input
	Err     error
}

func (e *Error) Error() string {
	if e.Input == "" {
		return fmt.Sprintf("jsonmerge: at %q: %v", e.Pointer, e.Err)
	}
	return fmt.Sprintf("jsonmerge: %s at %q: %v", e.Input, e.Pointer, e.Err)
}

func (e *Error) Unwrap() error { return e.Err }

// Merge answers preset with project merged into it, as compact JSON ended by \n.
//
// Objects merge member by member: a member in both is the two merged, one in either alone is
// taken as it is, and the project wins at every scalar. The preset's members keep its order, and
// members the project adds follow in the project's order. A list whose pointer listKeys names is
// keyed: each element is an object and its member named by listKeys is a string, its key. An
// element of the preset is merged with the project's element of the same key, in the preset's
// order, and the project's elements with a new key follow in its order. Every other list is the
// project's, whole. In a listKeys pointer each list index is written *, so "/rules/*/tags" names
// the tags list of every element of the list at /rules. An object member named * reads as a list
// index there too, so "/a/*" names the list at /a/* and, where /a is an object, its member "*".
//
// It refuses, with an *Error naming the input and the pointer: an input that is not one valid JSON
// value, with ErrNotOneValue or jsontext's *SyntacticError; a member name twice in one object, with
// ErrDuplicateName; a keyed place that is not a list, with ErrNotList; an element without its
// string key, with ErrNoKey; a key twice in one list, with ErrDuplicateKey; and an object or a list
// in one input where the other holds another kind, null included, with ErrKindClash. Unlike RFC
// 7386's merge patch, a null never deletes a preset's member. It reads no file.
func Merge(preset, project []byte, listKeys map[string]string) ([]byte, error) {
	t := keyTree(listKeys)
	p, err := parse("preset", preset, t)
	if err != nil {
		return nil, err
	}
	q, err := parse("project", project, t)
	if err != nil {
		return nil, err
	}
	m, err := merge(p, q, t, nil)
	if err != nil {
		return nil, err
	}
	var out bytes.Buffer
	enc := jsontext.NewEncoder(&out)
	if err := write(enc, m); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// node is one value: an object's names and values, a list's elements, or a scalar token.
type node struct {
	kind  jsontext.Kind
	names []string
	kids  []*node
	tok   jsontext.Token
}

// parse reads one input whole and holds its keyed lists to the key tree t.
func parse(input string, b []byte, t *keys) (*node, error) {
	d := jsontext.NewDecoder(bytes.NewReader(b))
	n, err := read(d)
	if err == nil {
		_, err = d.ReadToken()
		if err == nil {
			return nil, &Error{Input: input, Err: ErrNotOneValue}
		}
		if errors.Is(err, io.EOF) {
			return n, keyed(input, n, t, nil)
		}
	}
	if errors.Is(err, io.EOF) {
		return nil, &Error{Input: input, Err: ErrNotOneValue}
	}
	e := &Error{Input: input, Err: err}
	if se, ok := errors.AsType[*jsontext.SyntacticError](err); ok {
		e.Pointer, e.Err = string(se.JSONPointer), se
		if errors.Is(se, jsontext.ErrDuplicateName) {
			e.Err = ErrDuplicateName
		}
	}
	return nil, e
}

// next reads d's next token, its error wrapped for parse to place.
func next(d *jsontext.Decoder) (jsontext.Token, error) {
	tok, err := d.ReadToken()
	if err != nil {
		return tok, fmt.Errorf("jsonmerge: reading: %w", err)
	}
	return tok, nil
}

func read(d *jsontext.Decoder) (*node, error) {
	k := d.PeekKind()
	if k != '{' && k != '[' {
		tok, err := next(d)
		return &node{kind: k, tok: tok.Clone()}, err
	}
	if _, err := next(d); err != nil {
		return nil, err
	}
	end := jsontext.Kind('}')
	if k == '[' {
		end = ']'
	}
	n := &node{kind: k}
	for {
		if pk := d.PeekKind(); pk == end || pk == 0 {
			_, err := next(d)
			return n, err
		}
		if k == '{' {
			name, err := next(d)
			if err != nil {
				return nil, err
			}
			n.names = append(n.names, name.String())
		}
		kid, err := read(d)
		if err != nil {
			return nil, err
		}
		n.kids = append(n.kids, kid)
	}
}

// keyed holds each list of n that t keys to its key: each element an object whose key is a string,
// no key twice. at is n's place, nil for the whole input. A part of n that no listKeys pointer
// reaches is not walked.
func keyed(input string, n *node, t *keys, at *path) error {
	if t == nil {
		return nil
	}
	if t.keyed && n.kind != '[' {
		return &Error{Input: input, Pointer: at.pointer(), Err: ErrNotList}
	}
	var seen map[string]bool
	if t.keyed {
		seen = make(map[string]bool, len(n.kids))
	}
	for i, kid := range n.kids {
		kidAt := &path{up: at, in: n, i: i}
		if t.keyed {
			k, ok := keyOf(kid, t.key)
			if !ok {
				return &Error{Input: input, Pointer: kidAt.pointer(), Err: ErrNoKey}
			}
			if seen[k] {
				return &Error{Input: input, Pointer: kidAt.pointer(), Err: ErrDuplicateKey}
			}
			seen[k] = true
		}
		if err := keyed(input, kid, t.child(n, i), kidAt); err != nil {
			return err
		}
	}
	return nil
}

// keyOf answers the string n's member key holds, and false when n is not an object or that member
// is missing or not a string.
func keyOf(n *node, key string) (string, bool) {
	if n.kind != '{' {
		return "", false
	}
	for i, name := range n.names {
		if name == key && n.kids[i].kind == '"' {
			return n.kids[i].tok.String(), true
		}
	}
	return "", false
}

// merge answers p and q merged. t is their place's key tree, at their place in the preset.
func merge(p, q *node, t *keys, at *path) (*node, error) {
	container := p.kind == '{' || p.kind == '[' || q.kind == '{' || q.kind == '['
	switch {
	case container && p.kind != q.kind:
		return nil, &Error{Pointer: at.pointer(), Err: ErrKindClash}
	case p.kind == '{':
		return mergeObjects(p, q, t, at)
	case p.kind == '[' && t != nil && t.keyed:
		return mergeLists(p, q, t, at)
	}
	return q, nil
}

func mergeObjects(p, q *node, t *keys, at *path) (*node, error) {
	inQ := make(map[string]int, len(q.names))
	for i, name := range q.names {
		inQ[name] = i
	}
	out := &node{kind: '{'}
	for i, name := range p.names {
		kid := p.kids[i]
		if j, ok := inQ[name]; ok {
			var err error
			if kid, err = merge(kid, q.kids[j], t.child(p, i), &path{up: at, in: p, i: i}); err != nil {
				return nil, err
			}
			delete(inQ, name)
		}
		out.names, out.kids = append(out.names, name), append(out.kids, kid)
	}
	for j, name := range q.names {
		if _, ok := inQ[name]; ok {
			out.names, out.kids = append(out.names, name), append(out.kids, q.kids[j])
		}
	}
	return out, nil
}

func mergeLists(p, q *node, t *keys, at *path) (*node, error) {
	inQ := make(map[string]int, len(q.kids))
	for j, kid := range q.kids {
		k, _ := keyOf(kid, t.key) // keyed has held every element to its key
		inQ[k] = j
	}
	out := &node{kind: '['}
	for i, kid := range p.kids {
		k, _ := keyOf(kid, t.key)
		if j, ok := inQ[k]; ok {
			var err error
			if kid, err = merge(kid, q.kids[j], t.child(p, i), &path{up: at, in: p, i: i}); err != nil {
				return nil, err
			}
			delete(inQ, k)
		}
		out.kids = append(out.kids, kid)
	}
	for _, kid := range q.kids {
		if k, _ := keyOf(kid, t.key); hasKey(inQ, k) {
			out.kids = append(out.kids, kid)
		}
	}
	return out, nil
}

func hasKey(m map[string]int, k string) bool {
	_, ok := m[k]
	return ok
}

func write(enc *jsontext.Encoder, n *node) error {
	if n.kind != '{' && n.kind != '[' {
		return put(enc, n.tok)
	}
	begin, end := jsontext.BeginObject, jsontext.EndObject
	if n.kind == '[' {
		begin, end = jsontext.BeginArray, jsontext.EndArray
	}
	if err := put(enc, begin); err != nil {
		return err
	}
	for i, kid := range n.kids {
		if n.kind == '{' {
			if err := put(enc, jsontext.String(n.names[i])); err != nil {
				return err
			}
		}
		if err := write(enc, kid); err != nil {
			return err
		}
	}
	return put(enc, end)
}

// put writes tok, its error wrapped.
func put(enc *jsontext.Encoder, tok jsontext.Token) error {
	if err := enc.WriteToken(tok); err != nil {
		return fmt.Errorf("jsonmerge: writing: %w", err)
	}
	return nil
}

// keys is listKeys as a tree of RFC 6901 reference tokens, one node per token, so a walk finds the
// keyed lists without building the pointer of each place it passes. A list index is the token *.
type keys struct {
	key   string // the key member of the list that ends here, when keyed
	keyed bool
	next  map[string]*keys
}

// keyTree answers listKeys as a tree. A pointer that is neither "" nor starts with / names no place.
func keyTree(listKeys map[string]string) *keys {
	root := &keys{}
	for ptr, key := range listKeys {
		if ptr != "" && ptr[0] != '/' {
			continue
		}
		t := root
		if ptr != "" {
			for tok := range strings.SplitSeq(ptr[1:], "/") {
				if t.next[tok] == nil {
					if t.next == nil {
						t.next = map[string]*keys{}
					}
					t.next[tok] = &keys{}
				}
				t = t.next[tok]
			}
		}
		t.key, t.keyed = key, true
	}
	return root
}

// child answers the tree of n's kid i, nil when no listKeys pointer goes below it. A list's kid is
// *, and so is an object's member named *.
func (t *keys) child(n *node, i int) *keys {
	if t == nil || t.next == nil {
		return nil
	}
	if n.kind == '[' {
		return t.next["*"]
	}
	return t.next[escaper.Replace(n.names[i])]
}

// path is a place in an input: kid i of the object or list in, inside the place up. It is joined
// into a pointer only for a refusal, so a walk holds one small step per depth.
type path struct {
	up *path
	in *node
	i  int
}

// pointer answers the place as an RFC 6901 pointer, "" for the whole input.
func (p *path) pointer() string {
	var toks []string
	for ; p != nil; p = p.up {
		tok := strconv.Itoa(p.i)
		if p.in.kind == '{' {
			tok = escaper.Replace(p.in.names[p.i])
		}
		toks = append(toks, tok)
	}
	var b strings.Builder
	for _, tok := range slices.Backward(toks) {
		b.WriteString("/")
		b.WriteString(tok)
	}
	return b.String()
}

// escaper writes a member name as an RFC 6901 reference token.
var escaper = strings.NewReplacer("~", "~0", "/", "~1") //nolint:gochecknoglobals // the review of go-files#167: made once and only read, so a walk builds no replacer per name; a Replacer is safe for concurrent use
