package jsonmerge_test

import (
	"bytes"
	"encoding/json/jsontext"
	"errors"
	"runtime"
	"strings"
	"testing"

	"github.com/birdtable/go-files/jsonmerge"
)

// merged is Merge's answer, the test failing on a refusal.
func merged(t *testing.T, preset, project string, listKeys map[string]string) string {
	t.Helper()
	out, err := jsonmerge.Merge([]byte(preset), []byte(project), listKeys)
	if err != nil {
		t.Fatalf("Merge(%s, %s) = %v", preset, project, err)
	}
	return string(out)
}

// refused holds Merge's answer to a refusal: no bytes, an *Error at where, and want. where is the
// input and the pointer with a space between, either one left out where it is empty.
func refused(t *testing.T, preset, project string, listKeys map[string]string, where string, want error) {
	t.Helper()
	out, err := jsonmerge.Merge([]byte(preset), []byte(project), listKeys)
	var e *jsonmerge.Error
	if out != nil || !errors.As(err, &e) || strings.TrimSpace(e.Input+" "+e.Pointer) != where || !errors.Is(err, want) {
		t.Errorf("Merge(%q, %q) = %q, %v; want nothing and %v at %q", preset, project, out, err, want, where)
	}
}

// What it costs when this fails: a project's setting is lost under the preset's, or a preset's
// setting the project does not name is dropped.
func TestObjectsMergeMemberByMemberAndTheProjectWins(t *testing.T) {
	t.Parallel()
	got := merged(t, `{"a":1,"b":{"c":"x","d":1,"e":null,"g":{"h":[1],"i":0}},"f":true}`, `{"a":"two","b":{"d":null,"e":2.50,"g":{"i":1}}}`, nil)
	if want := `{"a":"two","b":{"c":"x","d":null,"e":2.50,"g":{"h":[1],"i":1}},"f":true}` + "\n"; got != want {
		t.Errorf("Merge = %s, want %s", got, want)
	}
	if got := merged(t, `{"\u0061":1,"b":1}`, `{"a":2}`, nil); got != `{"a":2,"b":1}`+"\n" {
		t.Errorf("a name spelled with an escape in one input and plainly in the other = %s, want one member", got)
	}
}

// What it costs when this fails: a merged config file reorders on every run, so its diff is noise.
func TestThePresetsOrderIsKeptAndNewMembersFollowInTheProjectsOrder(t *testing.T) {
	t.Parallel()
	got := merged(t, `{"z":1,"a":{"y":1,"b":2},"m":3}`, `{"q":0,"a":{"c":1,"b":9,"a":0},"m":4,"b":5}`, nil)
	if want := `{"z":1,"a":{"y":1,"b":9,"c":1,"a":0},"m":4,"q":0,"b":5}` + "\n"; got != want {
		t.Errorf("Merge = %s, want %s", got, want)
	}
}

// What it costs when this fails: a project's rule replaces every preset rule, or one rule turns
// into two.
func TestAKeyedListMergesElementByElementOnItsKey(t *testing.T) {
	t.Parallel()
	keys := map[string]string{"/rules": "id", "/rules/*/tags": "n"}
	preset := `{"rules":[{"id":"r1","on":true,"tags":[{"n":"t","w":1},{"n":"s"}]},{"id":"r2","on":true}]}`
	project := `{"rules":[{"id":"r3"},{"id":"r1","on":false,"tags":[{"n":"u"},{"n":"t","w":9}]}]}`
	got := merged(t, preset, project, keys)
	want := `{"rules":[{"id":"r1","on":false,"tags":[{"n":"t","w":9},{"n":"s"},{"n":"u"}]},{"id":"r2","on":true},{"id":"r3"}]}` + "\n"
	if got != want {
		t.Errorf("Merge = %s, want %s", got, want)
	}
	if got := merged(t, `[{"id":"a","v":1}]`, `[{"id":"a","v":2}]`, map[string]string{"": "id"}); got != `[{"id":"a","v":2}]`+"\n" {
		t.Errorf(`a top-level list keyed at the pointer "" = %s, want one element`, got)
	}
	if got := merged(t, `{"rules":[{"id":"\u0061","v":1},{"id":"b"}]}`, `{"rules":[{"id":"a","v":2}]}`, keys); got != `{"rules":[{"id":"a","v":2},{"id":"b"}]}`+"\n" {
		t.Errorf("a key spelled with an escape in one input and plainly in the other = %s, want one element", got)
	}
}

// What it costs when this fails: a list the caller never keyed is merged by position, and a
// preset's element the project meant to drop stays.
func TestAnUnkeyedListIsTheProjectsWhole(t *testing.T) {
	t.Parallel()
	got := merged(t, `{"l":[1,2,3],"o":[{"id":"a"}],"k":[{"id":"a","v":1}]}`, `{"l":[9],"o":[{"id":"b"}],"k":[{"id":"a","w":2}]}`, map[string]string{"/other": "id", "/k/*/x": "id"})
	if want := `{"l":[9],"o":[{"id":"b"}],"k":[{"id":"a","w":2}]}` + "\n"; got != want {
		t.Errorf("Merge = %s, want %s", got, want)
	}
}

// What it costs when this fails: a hand-edited file with a name twice is merged on one of the two
// values, and the person's other value is silently lost.
func TestADuplicateNameInEitherInputIsRefusedNamingItsPointer(t *testing.T) {
	t.Parallel()
	refused(t, `{"a":1,"a":2}`, `{}`, nil, "preset /a", jsonmerge.ErrDuplicateName)
	refused(t, `{"x":{"b":1,"b":2}}`, `{}`, nil, "preset /x/b", jsonmerge.ErrDuplicateName)
	refused(t, `{}`, `{"x":[0,{"a/b":1,"a/b":2}]}`, nil, "project /x/1/a~1b", jsonmerge.ErrDuplicateName)
	refused(t, `{}`, `{"a":1,"a":2}`, nil, "project /a", jsontext.ErrDuplicateName)
	refused(t, `{"a":1,"\u0061":2}`, `{}`, nil, "preset /a", jsonmerge.ErrDuplicateName)
}

// What it costs when this fails: an element with no key is merged with another keyless one, or
// appended as a second copy of a rule.
func TestAnElementWithoutItsKeyIsRefusedNamingItsPointer(t *testing.T) {
	t.Parallel()
	keys := map[string]string{"/r": "id", "/r/*/t": "n"}
	refused(t, `{"r":[{"id":"a"},{"v":1}]}`, `{}`, keys, "preset /r/1", jsonmerge.ErrNoKey)
	refused(t, `{}`, `{"r":[{"id":1}]}`, keys, "project /r/0", jsonmerge.ErrNoKey)
	refused(t, `{}`, `{"r":[{"id":null}]}`, keys, "project /r/0", jsonmerge.ErrNoKey)
	refused(t, `{}`, `{"r":["a"]}`, keys, "project /r/0", jsonmerge.ErrNoKey)
	refused(t, `{"r":[{"id":"a","t":[{"n":"x"},[]]}]}`, `{}`, keys, "preset /r/0/t/1", jsonmerge.ErrNoKey)
}

// What it costs when this fails: two elements of one key in an input, of which the merge keeps one
// and drops the other without a word.
func TestAKeyTwiceInOneListIsRefused(t *testing.T) {
	t.Parallel()
	keys := map[string]string{"/r": "id"}
	refused(t, `{"r":[{"id":"a"},{"id":"b"},{"id":"a"}]}`, `{}`, keys, "preset /r/2", jsonmerge.ErrDuplicateKey)
	refused(t, `{}`, `{"r":[{"id":"a"},{"id":"a"}]}`, keys, "project /r/1", jsonmerge.ErrDuplicateKey)
	refused(t, `{"r":[{"id":"a"},{"id":"\u0061"}]}`, `{}`, keys, "preset /r/1", jsonmerge.ErrDuplicateKey)
}

// What it costs when this fails: a project's list takes the place of a preset's object of
// settings, or the other way round, and the tool reads a config of the wrong shape.
func TestAKindClashIsRefusedNamingItsPointer(t *testing.T) {
	t.Parallel()
	refused(t, `{}`, `[]`, nil, "", jsonmerge.ErrKindClash)
	refused(t, `{"a":{"b":{}}}`, `{"a":{"b":[]}}`, nil, "/a/b", jsonmerge.ErrKindClash)
	refused(t, `{"a":[1]}`, `{"a":1}`, nil, "/a", jsonmerge.ErrKindClash)
	refused(t, `{"a":"s"}`, `{"a":{}}`, nil, "/a", jsonmerge.ErrKindClash)
	refused(t, `{"a~b":null}`, `{"a~b":[]}`, nil, "/a~0b", jsonmerge.ErrKindClash)
	refused(t, `{"r":[{"id":"x"},{"id":"y","v":{}}]}`, `{"r":[{"id":"y","v":[]}]}`, map[string]string{"/r": "id"}, "/r/1/v", jsonmerge.ErrKindClash)
	if got := merged(t, `{"a":1,"b":"s","c":null}`, `{"a":"one","b":null,"c":false}`, nil); got != `{"a":"one","b":null,"c":false}`+"\n" {
		t.Errorf("scalars of other kinds = %s, want the project's", got)
	}
}

// What it costs when this fails: a list the caller keyed is an object in one input, and is merged
// as an object without the key ever being checked.
func TestAKeyedPlaceThatIsNotAListIsRefused(t *testing.T) {
	t.Parallel()
	keys := map[string]string{"/r": "id"}
	refused(t, `{"r":{"id":"a"}}`, `{}`, keys, "preset /r", jsonmerge.ErrNotList)
	refused(t, `{}`, `{"r":"a"}`, keys, "project /r", jsonmerge.ErrNotList)
}

// What it costs when this fails: a member named * is keyed where the godoc says it is, or not,
// without the caller knowing which.
func TestAMemberNamedStarReadsAsAListIndexInListKeys(t *testing.T) {
	t.Parallel()
	keys := map[string]string{"/a/*": "n"}
	got := merged(t, `{"a":{"*":[{"n":"x","v":1},{"n":"z"}]}}`, `{"a":{"*":[{"n":"y"},{"n":"x","v":2}]}}`, keys)
	if want := `{"a":{"*":[{"n":"x","v":2},{"n":"z"},{"n":"y"}]}}` + "\n"; got != want {
		t.Errorf("Merge = %s, want %s", got, want)
	}
	refused(t, `{"a":{"*":{"t":[1]}}}`, `{}`, map[string]string{"/a/*/t": "n"}, "preset /a/*/t/0", jsonmerge.ErrNoKey)
}

// What it costs when this fails: an empty or cut file merges as nothing, or a second value after
// the first is dropped without a word.
func TestAnInputThatIsNotOneJSONValueIsRefused(t *testing.T) {
	t.Parallel()
	refused(t, ``, `{}`, nil, "preset", jsonmerge.ErrNotOneValue)
	refused(t, " \n\t", `{}`, nil, "preset", jsonmerge.ErrNotOneValue)
	refused(t, `{}`, `{} {}`, nil, "project", jsonmerge.ErrNotOneValue)
	for _, bad := range []string{`{"a":1,}`, `{"a":`, "{\"a\":\"\xff\"}", `{} x`} {
		_, err := jsonmerge.Merge([]byte(`{}`), []byte(bad), nil)
		var e *jsonmerge.Error
		var se *jsontext.SyntacticError
		if !errors.As(err, &e) || e.Input != "project" || !errors.As(err, &se) {
			t.Errorf("Merge of the project %q = %v, want a project *Error holding a *jsontext.SyntacticError", bad, err)
		}
	}
	// A file saved with a byte order mark, as Windows PowerShell 5.1 writes by default, is refused.
	bom := "\xEF\xBB\xBF{}"
	if _, err := jsonmerge.Merge([]byte(`{}`), []byte(bom), nil); err == nil || err.Error() != `jsonmerge: project at "": jsontext: invalid character '\ufeff' at start of value` {
		t.Errorf("Merge of a project with a byte order mark = %v, want the refusal a person reads", err)
	}
}

// What it costs when this fails: the caller's preset in memory changes under it, and the next
// project is merged into the last one's answer.
func TestMergeNeverChangesItsInputs(t *testing.T) {
	t.Parallel()
	preset, project := []byte(`{"a":{"b":1},"r":[{"id":"x"}]}`), []byte(`{"a":{"c":2},"r":[{"id":"x","v":1}]}`)
	p, q := bytes.Clone(preset), bytes.Clone(project)
	out, err := jsonmerge.Merge(preset, project, map[string]string{"/r": "id"})
	if err != nil || !bytes.Equal(preset, p) || !bytes.Equal(project, q) {
		t.Fatalf("Merge = %v, preset %s, project %s; want both as handed", err, preset, project)
	}
	out[0] = 'X'
	if !bytes.Equal(preset, p) || !bytes.Equal(project, q) {
		t.Errorf("the answer shares memory with an input")
	}
}

// deep answers an input nesting depth values: open, then the innermost value, then close, each
// written depth times.
func deep(open, inner, closer string, depth int) []byte {
	return []byte(strings.Repeat(open, depth) + inner + strings.Repeat(closer, depth))
}

// What it costs when this fails: a project file of a few hundred kilobytes, nested deep, makes
// Merge ask for gigabytes, and the program that merges a pull request's config runs out of memory.
func TestADeepInputCostsMemoryInItsLengthNotItsSquare(t *testing.T) {
	t.Parallel()
	const depth = 9_999 // with its innermost value, jsontext's limit of 10,000
	objects := deep(`{"abcd":`, `{}`, `}`, depth)
	for _, c := range []struct {
		name            string
		preset, project []byte
		where           string
	}{
		{"objects", objects, objects, ""},
		{"lists", deep(`[`, ``, `]`, depth), deep(`[`, ``, `]`, depth), ""},
		{"a clash at the bottom", objects, deep(`{"abcd":`, `[]`, `}`, depth), strings.Repeat("/abcd", depth)},
	} {
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		_, err := jsonmerge.Merge(c.preset, c.project, nil)
		runtime.ReadMemStats(&after)
		var e *jsonmerge.Error
		if (c.where == "") != (err == nil) || (err != nil && (!errors.As(err, &e) || e.Pointer != c.where)) {
			t.Errorf("%s: Merge = %v, want a refusal only at %q", c.name, err, c.where)
		}
		in := uint64(len(c.preset) + len(c.project))
		if got := after.TotalAlloc - before.TotalAlloc; got > 100*in {
			t.Errorf("%s: Merge of %d bytes allocated %d, more than 100 times its inputs", c.name, in, got)
		}
	}
}
