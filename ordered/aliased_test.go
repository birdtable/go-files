package ordered_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/birdtable/go-files/ordered"
)

// TestParseAliasedReadsAnAnchorAndItsAliasWhereTheyStand: a project's Taskfile shares a vars block
// between tasks with an anchor, and the reader gives each task the block's value.
//
// What it costs when this fails: a file that the tool it was written for reads is refused, or its
// shared block is lost.
func TestParseAliasedReadsAnAnchorAndItsAliasWhereTheyStand(t *testing.T) {
	t.Parallel()
	src := "x-tools: &tools\n  GO: go\ntasks:\n  a:\n    vars: *tools\n  b:\n    vars: *tools\n"
	v, err := ordered.ParseAliased([]byte(src))
	if err != nil {
		t.Fatalf("ParseAliased: %v", err)
	}
	doc, ok := v.(*ordered.Map)
	if !ok {
		t.Fatalf("got %T, want a mapping", v)
	}
	for _, task := range []string{"a", "b"} {
		vars := doc.Sub("tasks").Sub(task).Sub("vars")
		if vars == nil || vars.Str("GO") != "go" {
			t.Errorf("task %s: vars = %v, want GO: go", task, vars)
		}
	}
	if _, err := ordered.ParseStrict([]byte(src)); !errors.Is(err, ordered.ErrSyntax) {
		t.Errorf("ParseStrict kept its refusal of the anchor: err = %v", err)
	}
}

// TestParseAliasedStillRefusesWhatParseStrictRefusesBesidesTheAlias: a merge key, a tag and a key
// written twice stay refused, each with its line, and so does every alias used as a key, one that
// doubles nothing too, by both readers that allow an alias. An alias as a value is read.
//
// What it costs when this fails: the allowance for anchors lets a second reading of one key, or a
// tag, through, and the value kept is not the one a person sees written.
func TestParseAliasedStillRefusesWhatParseStrictRefusesBesidesTheAlias(t *testing.T) {
	t.Parallel()
	const aliasKey = ": the alias *x stands for a key written elsewhere; write the key out here"
	for name, c := range map[string]struct{ src, want string }{
		"merge key":                        {"a: &a {k: v}\nb:\n  <<: *a\n", "merge keys"},
		"tag":                              {"a: !custom v\n", "the tag"},
		"key twice":                        {"a: 1\na: 2\n", "the key a is written again, first at line 1"},
		"key twice, in an anchored block":  {"a: &a\n  k: 1\n  k: 2\nb: *a\n", "the key k is written again, first at line 2"},
		"the second key an alias":          {"k: &x a\nm:\n  a: 1\n  *x : 2\n", "line 4" + aliasKey},
		"the first an alias":               {"k: &x a\nm:\n  *x : 1\n  a: 2\n", "line 3" + aliasKey},
		"both aliases of one anchor":       {"k: &x a\nm:\n  *x : 1\n  *x : 2\n", "line 3" + aliasKey},
		"an alias of a quoted scalar":      {"k: &x \"a\"\nm:\n  a: 1\n  *x : 2\n", "line 4" + aliasKey},
		"an alias of the key itself":       {"&x a: 1\n*x : 2\n", "line 2" + aliasKey},
		"an alias key that doubles no key": {"k: &x b\nm:\n  a: 1\n  *x : 2\n", "line 4" + aliasKey},
		"an alias of a mapping as a key":   {"k: &x {a: 1}\nm:\n  *x : 2\n", "line 3" + aliasKey},
	} {
		for reader, read := range aliasedReaders() {
			if _, err := read([]byte(c.src)); !errors.Is(err, ordered.ErrSyntax) || !strings.Contains(err.Error(), c.want) {
				t.Errorf("%s, %s: err = %v, want it to say %q", reader, name, err, c.want)
			}
		}
	}
	for src, want := range map[string]string{
		"k: &x b\nm:\n  a: *x\n": `{"k": "b", "m": {"a": "b"}}`,
		"&x a: 1\nb: *x\n":       `{"a": 1, "b": "a"}`,
	} {
		for reader, read := range aliasedReaders() {
			if v, err := read([]byte(src)); err != nil || ordered.JSON(v, -1) != want {
				t.Errorf("%s of %q = %s, %v; want %s", reader, src, ordered.JSON(v, -1), err, want)
			}
		}
	}
}

// aliasedReaders is each reader that allows an alias and refuses one as a key.
func aliasedReaders() map[string]func([]byte) (any, error) {
	return map[string]func([]byte) (any, error){
		"ParseAliased":         ordered.ParseAliased,
		"ParseAliasedTextKeys": ordered.ParseAliasedTextKeys,
	}
}

// TestParseAliasedBoundsWhatAnAliasExpandsTo: a document whose aliases expand past the budget is
// refused with a SyntaxError that has the line of the alias that crosses it. The aliases on lines 2
// to 5 count 61,660 of 65,536 units, and the first on line 6 would count 55,554 more.
//
// What it costs when this fails: a document past the budget is read, or the refusal names another
// line.
func TestParseAliasedBoundsWhatAnAliasExpandsTo(t *testing.T) {
	t.Parallel()
	_, err := ordered.ParseAliased([]byte(laughs(5)))
	se, ok := errors.AsType[*ordered.SyntaxError](err)
	if !ok || se.Line != 6 || !strings.Contains(err.Error(), "line 6: aliases expand to more than") {
		t.Fatalf("err = %v, want a refusal at line 6 that the aliases expand past the budget", err)
	}
}

// TestParseAliasedTextKeysReadsAWorkflowWithAnchors: a plain key is its text, so a workflow's on: is
// read, a value is read by YAML 1.1 and an alias where it stands, and what ParseAliased refuses is
// refused, aliases past the budget too.
//
// What it costs when this fails: a workflow that shares a block by an anchor is refused, or its
// triggers are not found under on, or a document past the budget is read.
func TestParseAliasedTextKeysReadsAWorkflowWithAnchors(t *testing.T) {
	t.Parallel()
	v, err := ordered.ParseAliasedTextKeys([]byte("on: &on [push]\nagain: *on\nyes: off\n"))
	if err != nil {
		t.Fatalf("ParseAliasedTextKeys: %v", err)
	}
	if got, want := ordered.JSON(v, -1), `{"on": ["push"], "again": ["push"], "yes": false}`; got != want {
		t.Errorf("JSON = %s, want %s", got, want)
	}
	for name, c := range map[string]struct{ src, want string }{
		"merge key":  {"a: &a {k: v}\nb:\n  <<: *a\n", "merge keys"},
		"tagged key": {"!!bool on: x\n", "the tag !!bool"},
		"key twice":  {"on: 1\non: 2\n", "the key on is written again, first at line 1"},
		"alias bomb": {laughs(5), "aliases expand to more than"},
	} {
		if _, err := ordered.ParseAliasedTextKeys([]byte(c.src)); !errors.Is(err, ordered.ErrSyntax) || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: err = %v, want it to say %q", name, err, c.want)
		}
	}
}
