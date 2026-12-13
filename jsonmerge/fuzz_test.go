package jsonmerge_test

import (
	"bytes"
	"encoding/json/jsontext"
	"errors"
	"strings"
	"testing"

	"github.com/birdtable/go-files/jsonmerge"
)

// FuzzMerge merges any two inputs under one keyed list at /r and its tags at /r/*/t. Every
// refusal is an *Error of the preset, the project or the two. Every answer is one valid JSON
// value ended by \n, and merging the project into it again answers the same bytes, as a second
// merge after an upgrade does. Its seeds run in every go test, and nothing fuzzes it yet.
func FuzzMerge(f *testing.F) {
	for _, seed := range [][2]string{
		{`{}`, `{}`},
		{`{"a":1,"b":{"c":2}}`, `{"b":{"d":3},"e":[1]}`},
		{`{"r":[{"id":"a","t":[{"n":"x"}]},{"id":"b"}]}`, `{"r":[{"id":"c"},{"id":"a","t":[{"n":"y"}]}]}`},
		{`{"a":1,"a":2}`, `{}`},
		{`{"r":[{"v":1}]}`, `{}`},
		{`{"r":[{"id":"a"},{"id":"a"}]}`, `{}`},
		{`{"r":{}}`, `{}`},
		{`{"a":{}}`, `{"a":[]}`},
		{``, `{}`},
		{`{} {}`, `{}`},
		{"{\"a\":\"\xff\"}", `{}`},
		{`[1,2]`, `"s"`},
		{`{"a~/b":1}`, `{"a~/b":{"c":null}}`},
		{strings.Repeat(`{"a":`, 9_999) + `{}` + strings.Repeat(`}`, 9_999), strings.Repeat(`{"a":`, 9_999) + `[]` + strings.Repeat(`}`, 9_999)},
	} {
		f.Add([]byte(seed[0]), []byte(seed[1]))
	}
	keys := map[string]string{"/r": "id", "/r/*/t": "n"}
	f.Fuzz(func(t *testing.T, preset, project []byte) {
		out, err := jsonmerge.Merge(preset, project, keys)
		if err != nil {
			var e *jsonmerge.Error
			if !errors.As(err, &e) || (e.Input != "preset" && e.Input != "project" && e.Input != "") || out != nil {
				t.Fatalf("Merge = %q, %v; want nothing and an *Error", out, err)
			}
			return
		}
		if len(out) == 0 || out[len(out)-1] != '\n' || !jsontext.Value(bytes.TrimSuffix(out, []byte("\n"))).IsValid() {
			t.Fatalf("Merge = %q, want one valid JSON value ended by \\n", out)
		}
		again, err := jsonmerge.Merge(out, project, keys)
		if err != nil || !bytes.Equal(again, out) {
			t.Fatalf("Merge of the project into %q = %q, %v; want the same bytes", out, again, err)
		}
	})
}
