package ordered_test

import (
	"math"
	"reflect"
	"slices"
	"testing"

	"github.com/birdtable/go-files/ordered"
)

// What it costs when this fails: a program that asks for one kind of value is handed another, or panics
// on a document whose field is of a kind it did not expect.
func TestAMapAnswersAValueByItsKind(t *testing.T) {
	t.Parallel()
	v, err := ordered.ParseYAML([]byte("s: x\nl: [a, 1, {k: v}]\nm: {k: v}\nnone:\n"))
	if err != nil {
		t.Fatal(err)
	}
	m := v.(*ordered.Map)
	if m.Len() != 4 || !slices.Equal(m.Keys(), []string{"s", "l", "m", "none"}) {
		t.Errorf("the keys are %q", m.Keys())
	}
	if m.Str("s") != "x" || m.Str("l") != "" || m.Str("absent") != "" {
		t.Errorf("Str: %q, %q, %q", m.Str("s"), m.Str("l"), m.Str("absent"))
	}
	if len(m.List("l")) != 3 || m.List("s") != nil || m.List("absent") != nil {
		t.Errorf("List: %v, %v, %v", m.List("l"), m.List("s"), m.List("absent"))
	}
	if m.Sub("m").Str("k") != "v" || m.Sub("l") != nil || m.Sub("absent") != nil {
		t.Errorf("Sub: %v, %v, %v", m.Sub("m"), m.Sub("l"), m.Sub("absent"))
	}
	if got := ordered.Strings(m.List("l")); !slices.Equal(got, []string{"a"}) {
		t.Errorf("Strings = %q, want the one string", got)
	}
	if got := ordered.Maps(m.List("l")); len(got) != 1 || got[0].Str("k") != "v" {
		t.Errorf("Maps = %v, want the one mapping", got)
	}
	if m.ValOr("absent", "d") != "d" || m.ValOr("none", "d") != nil || m.Val("absent") != nil {
		t.Errorf("ValOr and Val: %v, %v, %v", m.ValOr("absent", "d"), m.ValOr("none", "d"), m.Val("absent"))
	}
	if ordered.Str("x") != "x" || ordered.Str(int64(3)) != "3" {
		t.Errorf("Str: %q, %q", ordered.Str("x"), ordered.Str(int64(3)))
	}
}

// What it costs when this fails: an optional field a person left empty is taken as set, or one they set
// as empty.
func TestTruthyIsFalseForAnEmptyValueOfEachKind(t *testing.T) {
	t.Parallel()
	for doc, want := range map[string]bool{
		"k:": false, "k: ''": false, "k: []": false, "k: {}": false, "k: false": false, "k: 0": false, "k: 0.0": false, "j: 1": false,
		"k: x": true, "k: [a]": true, "k: {a: b}": true, "k: true": true, "k: 3": true, "k: 0.5": true, "k: 2026-01-02": true,
	} {
		v, err := ordered.ParseYAML([]byte(doc))
		if err != nil {
			t.Fatalf("%q: %v", doc, err)
		}
		if got := v.(*ordered.Map).Truthy("k"); got != want {
			t.Errorf("%q: Truthy = %v, want %v", doc, got, want)
		}
	}
}

// What it costs when this fails: a schema takes a date or a NaN for a string or a number, or JSON is
// written that no reader takes.
func TestAValueWithNoJSONFormIsAnObjectNoScalarSchemaTakes(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		in   any
		want any
		json string
	}{
		"a date":   {ordered.Timestamp("2026-01-02"), map[string]any{"$yaml": "2026-01-02"}, `"2026-01-02"`},
		"NaN":      {math.NaN(), map[string]any{"$yaml": "nan"}, `{"$yaml": "nan"}`},
		"infinity": {math.Inf(-1), map[string]any{"$yaml": "-inf"}, `{"$yaml": "-inf"}`},
		"a float":  {1.5, 1.5, "1.5"},
	} {
		if got := ordered.Plain(c.in); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: Plain = %#v, want %#v", name, got, c.want)
		}
		if got := ordered.JSON(c.in, -1); got != c.json {
			t.Errorf("%s: JSON = %s, want %s", name, got, c.json)
		}
	}
}
