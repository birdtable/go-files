package jsonl_test

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/go-files/jsonl"
)

const (
	// longName is a member name of over 64 characters, which jsontext's own text cuts short.
	longName = "a-member-name-of-over-64-characters-that-a-message-cuts-short-and-a-field-does-not"

	// oddName is a member name JSON escapes, with the characters a JSON pointer escapes too.
	oddName = "a\"b\\c\n/~1é"
)

// quoted answers name as a JSON string.
func quoted(t *testing.T, name string) string {
	t.Helper()
	b, err := jsontext.AppendQuote(nil, name)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// wantMember fails the test unless err matches want and holds a MemberError of the member path.
func wantMember(t *testing.T, err, want error, path ...string) {
	t.Helper()
	var m *jsonl.MemberError
	if !errors.Is(err, want) || !errors.As(err, &m) {
		t.Fatalf("the error is %v, want one that matches %v and holds a *MemberError", err, want)
	}
	if !slices.Equal(m.Member, path) {
		t.Fatalf("Member of %v is %q, want %q", err, m.Member, path)
	}
}

// What it costs when this fails: a program that tells its user which member a line was refused for
// names another one, or a name cut short.
func TestAReadsRefusalNamesTheMember(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"b", longName, oddName, "0"} {
		n := quoted(t, name)
		for _, c := range []struct {
			line string
			want error
			path []string
		}{
			{`{` + n + `:1,` + n + `:2}`, jsonl.ErrDuplicateName, []string{name}},
			{`{"a":{` + n + `:{},"z":1,` + n + `:2}}`, jsonl.ErrDuplicateName, []string{"a", name}},
			{`{"a":[{` + n + `:1,` + n + `:2}]}`, jsonl.ErrDuplicateName, []string{"a", name}},
			{`{"a":[7,{"0":[[],{` + n + `:1,` + n + `:2}]}]}`, jsonl.ErrDuplicateName, []string{"a", "0", name}},
			{`{` + n + `:{"y":1,"y":2}}`, jsonl.ErrDuplicateName, []string{name, "y"}},
			{`{"z":1,` + n + `:2}`, jsonl.ErrNotCanonical, []string{name}},
			{`{"a":[7,{"0":[[],{"z":1,` + n + `:2}]}]}`, jsonl.ErrNotCanonical, []string{"a", "0", name}},
			{`{` + n + `:{"z":1,"y":2}}`, jsonl.ErrNotCanonical, []string{name, "y"}},
		} {
			_, err := readAll[map[string]any](c.line+"\n", jsonl.Canonical())
			wantMember(t, err, c.want, c.path...)
			var le *jsonl.LineError
			if !errors.As(err, &le) || le.Line != 1 {
				t.Fatalf("Next of %s = %v, want a *LineError of line 1", c.line, err)
			}
			if errors.Is(c.want, jsonl.ErrDuplicateName) {
				_, err = readAll[map[string]any](c.line + "\n")
				wantMember(t, err, c.want, c.path...)
			}
		}
	}
}

// What it costs when this fails: a program that cannot write a record cannot tell its user which
// member to change, or names one that is right.
func TestMarshalsRefusalNamesTheMember(t *testing.T) {
	t.Parallel()
	type embedding struct {
		A     int            `json:"a"`
		Extra jsontext.Value `json:",embed"`
	}
	for _, name := range []string{"b", longName, oddName, "0"} {
		n := quoted(t, name)
		twice := dup(`{` + n + `:1,"z":[{}],` + n + `:2}`)
		for _, c := range []struct {
			v    any
			want error
			path []string
		}{
			{twice, jsonl.ErrDuplicateName, []string{name}},
			{map[string]any{"a": []any{7, map[string]dup{"0": twice}}}, jsonl.ErrDuplicateName, []string{"a", "0", name}},
			{map[string]int64{name: math.MaxInt64}, jsonl.ErrInexactInteger, []string{name}},
			{map[string]any{name: []int64{1, math.MaxInt64}}, jsonl.ErrInexactInteger, []string{name}},
			{map[string]any{"a": []any{7, map[string]any{"0": []any{1, map[string]int64{name: math.MaxInt64}}}}}, jsonl.ErrInexactInteger, []string{"a", "0", name}},
			{map[string]int64{"~z": math.MaxInt64, name: math.MaxInt64, " ": 1}, jsonl.ErrInexactInteger, []string{name}},
		} {
			_, err := jsonl.Marshal(c.v)
			wantMember(t, err, c.want, c.path...)
		}
	}
	_, err := jsonl.Marshal(embedding{A: 1, Extra: jsontext.Value(`{"b":1,"a":2}`)})
	wantMember(t, err, jsonl.ErrDuplicateName, "a")
}

// within is a value whose MarshalJSON marshals another itself, so that json.Marshal's error counts
// its pointer from that value and not from the line.
type within struct{ v any }

func (w within) MarshalJSON() ([]byte, error) { return json.Marshal(w.v) } //nolint:wrapcheck // the error as json gives it is what the test hands on

// What it costs when this fails: a refusal with no one member to blame names one all the same, and
// its reader mends what is right; or a refusal of the whole line is taken for one of a member.
func TestNoMemberIsNamedWhereNoneIsKnown(t *testing.T) {
	t.Parallel()
	for _, line := range []string{`{ "a":1}`, `{"\u0061":1}`, `{"a":"\u0061"}`, `{"a":1.0}`, `{"a":9223372036854775807}`} {
		_, err := readAll[map[string]any](line+"\n", jsonl.Canonical())
		wantMember(t, err, jsonl.ErrNotCanonical)
	}
	_, err := readAll[map[string]any](`{"a":1}`, jsonl.Canonical())
	wantMember(t, err, jsonl.ErrNotCanonical)
	_, err = jsonl.Marshal(map[string]any{"a": map[string]int{"b": 1}, "x": within{map[string]dup{"a": `{"b":1,"b":2}`}}})
	wantMember(t, err, jsonl.ErrDuplicateName)

	var m *jsonl.MemberError
	for _, line := range []string{``, ` `, `[{"a":1}]`, `{"a":1,}`, "{\"a\":1}\r", `{"a":"` + strings.Repeat("x", 100) + `"}`} {
		if _, err := readAll[map[string]any](line+"\n", jsonl.MaxLine(50)); err == nil || errors.As(err, &m) {
			t.Errorf("Next of %q = %v, want a refusal that holds no *MemberError", line, err)
		}
	}
	if _, err := jsonl.Marshal([]int{1}); !errors.Is(err, jsonl.ErrNotObject) || errors.As(err, &m) {
		t.Errorf("Marshal of a list = %v, want ErrNotObject and no *MemberError", err)
	}
}

// What it costs when this fails: a program that prints or matches a refusal's text reads another
// one than before the member was named beside it.
func TestAMemberErrorSaysWhatItsErrSays(t *testing.T) {
	t.Parallel()
	_, err := jsonl.Marshal(map[string]int64{"a": math.MaxInt64})
	if err == nil || err.Error() != jsonl.ErrInexactInteger.Error() {
		t.Errorf("Marshal of an inexact integer says %q, want %q", err, jsonl.ErrInexactInteger)
	}
	_, err = readAll[map[string]any](`{ "a":1}`+"\n", jsonl.Canonical())
	if want := "line 1: " + jsonl.ErrNotCanonical.Error(); err == nil || err.Error() != want {
		t.Errorf("Next of a line that is not canonical says %q, want %q", err, want)
	}
	_, err = readAll[map[string]any](`{"a":1,"a":2}` + "\n")
	var syntax *jsontext.SyntacticError
	if !errors.As(err, &syntax) {
		t.Fatalf("Next of a duplicate name = %v, want it to hold jsontext's *SyntacticError", err)
	}
	if want := "line 1: " + jsonl.ErrDuplicateName.Error() + ": " + syntax.Error(); err.Error() != want {
		t.Errorf("Next of a duplicate name says %q, want %q", err, want)
	}
}
