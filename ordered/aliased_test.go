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
// written twice stay refused, each with its line, by both readers that allow an alias. A key an
// alias writes is the key it stands for, whichever of the two is the alias; an alias of another key
// is read.
//
// What it costs when this fails: the allowance for anchors lets a second reading of one key, or a
// tag, through, and the value kept is not the one a person sees written.
func TestParseAliasedStillRefusesWhatParseStrictRefusesBesidesTheAlias(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct{ src, want string }{
		"merge key":                       {"a: &a {k: v}\nb:\n  <<: *a\n", "merge keys"},
		"tag":                             {"a: !custom v\n", "the tag"},
		"key twice":                       {"a: 1\na: 2\n", "the key a is written again, first at line 1"},
		"key twice, in an anchored block": {"a: &a\n  k: 1\n  k: 2\nb: *a\n", "the key k is written again, first at line 2"},
		"key twice, the second an alias":  {"k: &x a\nm:\n  a: 1\n  *x : 2\n", "line 4: the key a is written again, first at line 3"},
		"key twice, the first an alias":   {"k: &x a\nm:\n  *x : 1\n  a: 2\n", "line 4: the key a is written again, first at line 3"},
		"key twice, both aliases":         {"k: &x a\nm:\n  *x : 1\n  *x : 2\n", "line 4: the key a is written again, first at line 3"},
		"key twice, by two anchors":       {"k: [&x a, &y a]\nm:\n  *x : 1\n  *y : 2\n", "line 4: the key a is written again, first at line 3"},
		"key twice, an alias of a quoted": {"k: &x \"a\"\nm:\n  a: 1\n  *x : 2\n", "line 4: the key a is written again, first at line 3"},
		"key twice, an alias of the key":  {"&x a: 1\n*x : 2\n", "line 2: the key a is written again, first at line 1"},
	} {
		for reader, read := range aliasedReaders() {
			if _, err := read([]byte(c.src)); !errors.Is(err, ordered.ErrSyntax) || !strings.Contains(err.Error(), c.want) {
				t.Errorf("%s, %s: err = %v, want it to say %q", reader, name, err, c.want)
			}
		}
	}
	for reader, read := range aliasedReaders() {
		v, err := read([]byte("k: &x b\nm:\n  a: 1\n  *x : 2\n"))
		if err != nil {
			t.Errorf("%s: an alias of another key: %v, want it read", reader, err)
			continue
		}
		if got, want := ordered.JSON(v, -1), `{"k": "b", "m": {"a": 1, "b": 2}}`; got != want {
			t.Errorf("%s: an alias of another key: %s, want %s", reader, got, want)
		}
	}
}

// aliasedReaders is each reader that allows an alias and refuses a key written twice.
func aliasedReaders() map[string]func([]byte) (any, error) {
	return map[string]func([]byte) (any, error){
		"ParseAliased":         ordered.ParseAliased,
		"ParseAliasedTextKeys": ordered.ParseAliasedTextKeys,
	}
}

// TestParseAliasedBoundsWhatAnAliasExpandsTo: a document of aliases of aliases ends in an error
// that names the alias's line, as ParseYAML's does, and not in a parse that grows with each level.
//
// What it costs when this fails: allowing the alias has dropped the guard against an alias bomb.
func TestParseAliasedBoundsWhatAnAliasExpandsTo(t *testing.T) {
	t.Parallel()
	_, err := ordered.ParseAliased([]byte(laughs(12)))
	if !errors.Is(err, ordered.ErrSyntax) || !strings.Contains(err.Error(), "aliases expand to more than") {
		t.Fatalf("err = %v, want a refusal that the aliases expand past the budget", err)
	}
}

// TestParseAliasedTextKeysReadsAWorkflowWithAnchors: a plain key is its text, so a workflow's on: is
// read, a value is read by YAML 1.1 and an alias where it stands, and what ParseAliased refuses is
// refused, an alias bomb within the same budget.
//
// What it costs when this fails: a workflow that shares a block by an anchor is refused, or its
// triggers are not found under on, or a bomb is read through the one reader with no guard.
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
		"alias bomb": {laughs(12), "aliases expand to more than"},
	} {
		if _, err := ordered.ParseAliasedTextKeys([]byte(c.src)); !errors.Is(err, ordered.ErrSyntax) || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: err = %v, want it to say %q", name, err, c.want)
		}
	}
}
