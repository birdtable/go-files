package ordered_test

import (
	"encoding/json"
	"errors"
	"math"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/birdtable/go-files/ordered"
)

// What it costs when this fails: a plain scalar is read as another value than a YAML 1.1 loader
// gives it.
func TestResolveYAML11(t *testing.T) {
	t.Parallel()
	tests := []struct {
		in   string
		want any
	}{
		{"v: plain", "plain"},
		{"v: yes", true},
		{"v: Off", false},
		{"v: ~", nil},
		{"v:", nil},
		{"v: 010", int64(8)},
		{"v: 0x1f", int64(31)},
		{"v: 1_000", int64(1000)},
		{"v: 1:30", int64(90)},
		{"v: 1.5", 1.5},
		{"v: 1e5", "1e5"},
		{"v: 0.24.0", "0.24.0"},
		{`v: "yes"`, "yes"},
		{"v: '010'", "010"},
		{"v: !!str 12", "12"},
		{"v: 2026-01-02", ordered.Timestamp("2026-01-02")},
		{"v: |\n  two\n  lines\n", "two\nlines\n"},
	}
	for _, tc := range tests {
		t.Run(tc.in, func(t *testing.T) {
			t.Parallel()
			v, err := ordered.ParseYAML([]byte(tc.in))
			if err != nil {
				t.Fatalf("ParseYAML: %v", err)
			}
			m, ok := v.(*ordered.Map)
			if !ok {
				t.Fatalf("got %T, want a map", v)
			}
			got, _ := m.Get("v")
			if got != tc.want {
				t.Errorf("v = %#v, want %#v", got, tc.want)
			}
		})
	}
}

// What it costs when this fails: a document is read though its keys are not text, it merges a
// mapping, or it is two documents.
func TestParseYAMLRefuses(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		in   string
	}{
		{"boolean key", "on: 2026-01-02\n"},
		{"merge key", "a: &x {b: 1}\nc:\n  <<: *x\n"},
		{"two documents", "a: 1\n---\nb: 2\n"},
		{"bad indent", "a:\n  - b\n c: d\n"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			_, err := ordered.ParseYAML([]byte(tc.in))
			if !errors.Is(err, ordered.ErrSyntax) {
				t.Errorf("ParseYAML error = %v, want ErrSyntax", err)
			}
		})
	}
}

// TestParseTextKeysReadsAKeyAsGitHubReadsAWorkflows: a plain key is its text, so a workflow's on:
// is read, where ParseYAML refuses it as true; a value is read as ParseYAML reads it, a tagged key
// is still refused, and an alias bomb is refused within the same budget.
//
// What it costs when this fails: a workflow's triggers are not found under on, since the key was
// read as true.
func TestParseTextKeysReadsAKeyAsGitHubReadsAWorkflows(t *testing.T) {
	t.Parallel()
	v, err := ordered.ParseTextKeys([]byte("on:\n  push:\nyes: on\n10: x\nnull: 1\n"))
	if err != nil {
		t.Fatalf("ParseTextKeys: %v", err)
	}
	if got, want := ordered.JSON(v, -1), `{"on": {"push": null}, "yes": true, "10": "x", "null": 1}`; got != want {
		t.Errorf("JSON = %s, want %s", got, want)
	}
	for name, doc := range map[string]string{
		"a tagged key":  "!!bool on: x\n",
		"a merge key":   "a: &x {b: 1}\nc:\n  <<: *x\n",
		"an alias bomb": laughs(9),
	} {
		if _, err := ordered.ParseTextKeys([]byte(doc)); !errors.Is(err, ordered.ErrSyntax) {
			t.Errorf("%s: err %v, want ErrSyntax", name, err)
		}
	}
}

// What it costs when this fails: a document is written back with its keys in another order, or a
// message names the wrong line.
func TestKeyOrderAndLines(t *testing.T) {
	t.Parallel()
	v, err := ordered.ParseYAML([]byte("b: 1\na: 2\nlist:\n  - x: 1\n    y: 2\n  - z: 3\nb: 9\n"))
	if err != nil {
		t.Fatalf("ParseYAML: %v", err)
	}
	m, ok := v.(*ordered.Map)
	if !ok {
		t.Fatalf("got %T, want a map", v)
	}
	if got, want := ordered.JSON(m, -1), `{"b": 9, "a": 2, "list": [{"x": 1, "y": 2}, {"z": 3}]}`; got != want {
		t.Errorf("JSON = %s, want %s", got, want)
	}
	if got := ordered.LineAt(m, []string{"list", "1", "z"}); got != 6 {
		t.Errorf("LineAt list/1/z = %d, want 6", got)
	}
}

// TestEveryMappingAndKeyKnowsItsLine holds the line-position API the package comment documents: a
// mapping's line, a key's line, the last line of a key written twice, and line 0 for a key that is
// not there.
//
// What it costs when this fails: a program that edits a file in place writes over a line that is
// not its own.
func TestEveryMappingAndKeyKnowsItsLine(t *testing.T) {
	t.Parallel()
	v, err := ordered.ParseYAML([]byte("\n\nid: a\nrule:\n  note: x\nid: b\n"))
	if err != nil {
		t.Fatalf("ParseYAML: %v", err)
	}
	m := v.(*ordered.Map)
	if m.Line != 3 {
		t.Errorf("the mapping starts on line %d, want 3", m.Line)
	}
	if got := m.KeyLine("rule"); got != 4 {
		t.Errorf("KeyLine(rule) = %d, want 4", got)
	}
	if got := m.KeyLine("id"); got != 6 {
		t.Errorf("KeyLine(id) = %d, want 6, the line of its last write", got)
	}
	if got := m.KeyLine("absent"); got != 0 {
		t.Errorf("KeyLine(absent) = %d, want 0", got)
	}
	if keys := m.Keys(); len(keys) != 2 || keys[0] != "id" {
		t.Errorf("Keys() = %q, want id first", keys)
	}
}

// What it costs when this fails: the bytes of a JSON file made here change though its value did
// not.
func TestJSON(t *testing.T) {
	t.Parallel()
	m := ordered.NewMap(0)
	m.Set("s", "é <&> \u2028 \"q\" \\ \n\t\x01", 0)
	m.Set("empty", []any{}, 0)
	m.Set("obj", ordered.NewMap(0), 0)
	m.Set("l", []any{true, nil, int64(-3), 2.5}, 0)
	want := "{\n \"s\": \"é <&> \u2028 \\\"q\\\" \\\\ \\n\\t\\u0001\",\n \"empty\": [],\n \"obj\": {},\n \"l\": [\n  true,\n  null,\n  -3,\n  2.5\n ]\n}"
	if got := ordered.JSON(m, 1); got != want {
		t.Errorf("JSON:\n got  %q\n want %q", got, want)
	}
}

// What it costs when this fails: the bytes of each float in a JSON or YAML file made here change
// though its value did not.
func TestFloatRepr(t *testing.T) {
	t.Parallel()
	tests := []struct {
		in   float64
		want string
	}{
		{1, "1.0"},
		{1.5, "1.5"},
		{0.1, "0.1"},
		{1e6, "1000000.0"},
		{1e15, "1000000000000000.0"},
		{1e16, "1e+16"},
		{1.5e16, "1.5e+16"},
		{0.0001, "0.0001"},
		{0.00001, "1e-05"},
		{-2.25, "-2.25"},
		{1e100, "1e+100"},
		{math.Inf(1), "inf"},
	}
	for _, tc := range tests {
		if got := ordered.FloatRepr(tc.in); got != tc.want {
			t.Errorf("FloatRepr(%v) = %s, want %s", tc.in, got, tc.want)
		}
	}
}

// What it costs when this fails: a message shows a value with a control character raw, or as
// another value.
func TestRepr(t *testing.T) {
	t.Parallel()
	tests := []struct {
		in   any
		want string
	}{
		{"plain", "'plain'"},
		{"it's", `"it's"`},
		{`it's "x"`, `'it\'s "x"'`},
		{"a\\b\n", `'a\\b\n'`},
		{"\x1b", `'\x1b'`},
		{[]any{"a", int64(1), nil, true}, "['a', 1, None, True]"},
	}
	for _, tc := range tests {
		if got := ordered.Repr(tc.in); got != tc.want {
			t.Errorf("Repr(%#v) = %s, want %s", tc.in, got, tc.want)
		}
	}
}

// FuzzParseYAML holds the loader to two promises on any input: it never
// panics, and a document it accepts encodes to valid JSON. It runs in CI's
// daily run; go test runs its seeds.
func FuzzParseYAML(f *testing.F) {
	for _, seed := range []string{
		"name: base\nitems:\n  - id: base.x.1\n",
		"a: &x [1, 2]\nb: *x\n",
		"on: yes\n",
		"v: 1:2:3.5\n",
		"- - - [\n",
		"a: !!binary aGk=\n",
		"v: [.nan, .inf, -.inf]\n",
	} {
		f.Add([]byte(seed))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		v, err := ordered.ParseYAML(data)
		if err != nil {
			return
		}
		for _, indent := range []int{-1, 1} {
			if out := ordered.JSON(v, indent); !json.Valid([]byte(out)) {
				t.Fatalf("JSON(indent %d) is not valid JSON:\n%s", indent, out)
			}
		}
		if _, err := json.Marshal(ordered.Plain(v)); err != nil {
			t.Fatalf("Plain does not marshal: %v", err)
		}
	})
}

// TestAKeyWrittenTwiceIsReportedWhereItRepeats: the map keeps the last value, and Repeats says the
// key, the line before and the line again, so a reader that refuses a repeat can name both.
//
// What it costs when this fails: a reader that refuses a repeated key cannot say where the two are,
// or does not see them.
func TestAKeyWrittenTwiceIsReportedWhereItRepeats(t *testing.T) {
	t.Parallel()
	v, err := ordered.ParseYAML([]byte("a: 1\nb:\n  c: 1\n  c: 2\na: 3\na: 4\n"))
	if err != nil {
		t.Fatal(err)
	}
	m := v.(*ordered.Map)
	if got, want := m.Repeats(), []ordered.Repeat{{Key: "a", First: 1, Again: 5}, {Key: "a", First: 5, Again: 6}}; !slices.Equal(got, want) {
		t.Errorf("top: %v, want %v", got, want)
	}
	if got, want := m.Sub("b").Repeats(), []ordered.Repeat{{Key: "c", First: 3, Again: 4}}; !slices.Equal(got, want) {
		t.Errorf("b: %v, want %v", got, want)
	}
	if got, _ := m.Get("a"); got != int64(4) {
		t.Errorf("a = %v, want its last value", got)
	}
	once, err := ordered.ParseYAML([]byte("a: 1\nb: 2\n"))
	if err != nil || len(once.(*ordered.Map).Repeats()) != 0 {
		t.Errorf("each key once: %v, %v; want no repeat", once, err)
	}
}

// TestParseYAMLDoesNotShowAKeyThatIsAMappingOrAList: such a key holds whatever its file wrote
// there, a secret among it, so the refusal names its kind and none of its words. A key of one word,
// as true or 3, is shown, to be quoted.
//
// What it costs when this fails: a refusal prints what a file holds, a token among it, into a log.
func TestParseYAMLDoesNotShowAKeyThatIsAMappingOrAList(t *testing.T) {
	t.Parallel()
	const head = "line 1: a mapping key must be a string, got "
	const rest = ", not shown; quote it if it is text"
	for _, tc := range []struct{ in, want string }{
		{"a: {{token: made-up}: 1}\n", head + "a mapping" + rest},
		{"? [token, made-up]\n: 1\n", head + "a list" + rest},
		{"a: {[made-up]: 1}\n", head + "a list" + rest},
		{"a: {{ made-up }}\n", head + "a mapping" + rest},
		{"a: {{ 271828 }}\n", head + "a mapping" + rest},
		{"a: {{ 99999999999999999999 }}\n", head + "a mapping" + rest},
		{"a: {{made-up: 1, made-up: 2}: 1}\n", head + "a mapping" + rest},
		{"a: {[!made-up x]: 1}\n", head + "a list" + rest},
		{"a: {!made-up {b: 1}: 1}\n", head + "a mapping" + rest},
		{"true: 1\n", head + "True"},
		{"3: 1\n", head + "3"},
	} {
		for name, read := range map[string]func([]byte) (any, error){
			"ParseYAML":     ordered.ParseYAML,
			"ParseStrict":   ordered.ParseStrict,
			"ParseStrict12": ordered.ParseStrict12,
			"ParseAliased":  ordered.ParseAliased,
		} {
			_, err := read([]byte(tc.in))
			var se *ordered.SyntaxError
			if !errors.As(err, &se) || se.Detail != tc.want {
				t.Errorf("%s of %q: %v; want %q", name, tc.in, err, tc.want)
			}
		}
	}
	// An alias of such a key is refused at its own line, by the kind of what it stands for.
	for in, kind := range map[string]string{
		"k: &x {made-up: 1}\nm:\n  *x : 2\n": "a mapping",
		"k: &x [271828]\nm:\n  *x : 2\n":     "a list",
	} {
		for name, read := range map[string]func([]byte) (any, error){"ParseYAML": ordered.ParseYAML, "ParseTextKeys": ordered.ParseTextKeys} {
			if _, err := read([]byte(in)); err == nil || err.Error() != "yaml: line 3: a mapping key must be a string, got "+kind+rest {
				t.Errorf("%s of %q: %v; want %s refused by its kind", name, in, err, kind)
			}
		}
	}
}

// looseReaders is each reader that keeps the last of a key written twice.
func looseReaders() map[string]func([]byte) (any, error) {
	return map[string]func([]byte) (any, error){"ParseYAML": ordered.ParseYAML, "ParseTextKeys": ordered.ParseTextKeys}
}

// TestAKeyRepeatedThroughAnAliasIsReported: a key an alias writes is the key it stands for to
// ParseYAML and ParseTextKeys, so where that key is there already the last value is kept and Repeats
// lists it, whichever of the two is the alias. An alias of a word YAML 1.1 types is refused as a key.
//
// What it costs when this fails: a value of a file is dropped, and no list says so.
func TestAKeyRepeatedThroughAnAliasIsReported(t *testing.T) {
	t.Parallel()
	for name, read := range looseReaders() {
		for _, in := range []string{"k: &x a\nm:\n  a: 1\n  *x : 2\n", "k: &x a\nm:\n  *x : 1\n  a: 2\n"} {
			v, err := read([]byte(in))
			if err != nil {
				t.Errorf("%s of %q: %v", name, in, err)
				continue
			}
			m := v.(*ordered.Map).Sub("m")
			if want := []ordered.Repeat{{Key: "a", First: 3, Again: 4}}; m.Val("a") != int64(2) || m.Len() != 1 || !slices.Equal(m.Repeats(), want) {
				t.Errorf("%s of %q = %s, repeats %v; want a: 2 and %v", name, in, ordered.JSON(m, -1), m.Repeats(), want)
			}
		}
		if _, err := read([]byte("k: &x on\nm:\n  a: 1\n  *x : 2\n")); err == nil || err.Error() != "yaml: line 4: a mapping key must be a string, got True" {
			t.Errorf("%s of an alias of on as a key: %v, want it refused at line 4", name, err)
		}
	}
}

// TestATagIsHeldToWhatItIsOn: ParseYAML and ParseTextKeys read a core tag on a value of its own kind,
// and refuse one on another, and any other tag, on a mapping and a list as on a scalar.
//
// What it costs when this fails: a value a file says is of one kind is read as another, or a tag
// that asks for more than a value, as one for an encrypted block does, is passed over.
func TestATagIsHeldToWhatItIsOn(t *testing.T) {
	t.Parallel()
	for name, read := range looseReaders() {
		for in, want := range map[string]any{
			"!!int 12":                      int64(12),
			"!!int 0x1f":                    int64(31),
			"!!float 1":                     1.0,
			"!!float 010":                   8.0,
			"!!float 1:30":                  90.0,
			"!!float 1.5":                   1.5,
			"!!float -9_223372036854775809": -float64(1 << 63),
			"!!bool yes":                    true,
			"!!null ~":                      nil,
			"!!null":                        nil,
			"!!str 12":                      "12",
			"!!timestamp 2026-01-02":        ordered.Timestamp("2026-01-02"),
		} {
			v, err := read([]byte("v: " + in + "\n"))
			if err != nil || v.(*ordered.Map).Val("v") != want {
				t.Errorf("%s of %q: %v, %v; want %#v", name, in, v, err, want)
			}
		}
		if v, err := read([]byte("v: !!map {a: !!seq [1]}\n")); err != nil || ordered.JSON(v, -1) != `{"v": {"a": [1]}}` {
			t.Errorf("%s of a mapping and a list with their own tags: %v, %v", name, v, err)
		}
		for in, want := range map[string]string{
			"!!int abc":            "the tag !!int does not hold what is written under it",
			"!!int 1.5":            "the tag !!int does not hold",
			"!!int":                "the tag !!int does not hold",
			"!!float abc":          "the tag !!float does not hold",
			"!!float 1.0e+999":     "float 1.0e+999: value out of range",
			"!!bool maybe":         "the tag !!bool does not hold",
			"!!bool 1":             "the tag !!bool does not hold",
			"!!null abc":           "the tag !!null does not hold",
			"!!timestamp tomorrow": "the tag !!timestamp does not hold",
			"!vault {x: 1}":        "tag !vault is not supported",
			"!vault [x]":           "tag !vault is not supported",
			"!!str [a]":            "tag !!str is not supported",
			"!!set {a}":            "tag !!set is not supported",
			"!!seq {a: 1}":         "tag !!seq is not supported",
			"!!map [a]":            "tag !!map is not supported",
		} {
			if _, err := read([]byte("a: 1\nv: " + in + "\n")); !errors.Is(err, ordered.ErrSyntax) || !strings.Contains(err.Error(), "line 2: "+want) {
				t.Errorf("%s of %q: %v; want it refused with %q", name, in, err, want)
			}
		}
	}
}

// TestManyTagDirectivesAreRefusedBeforeTheParse: 16 lines that begin with %TAG are read and one more
// is refused with its line, by every reader and LooseSwitches, at each line break the parser knows. A
// %TAG that begins no line does not count.
//
// What it costs when this fails: a file of directives takes the square of its length to read.
func TestManyTagDirectivesAreRefusedBeforeTheParse(t *testing.T) {
	t.Parallel()
	doc := func(n int, end string) []byte {
		var b strings.Builder
		for i := range n {
			b.WriteString("%TAG !a" + strconv.Itoa(i) + "! !" + end)
		}
		return []byte(b.String() + "---" + end + "a: 1" + end)
	}
	readers := looseReaders()
	readers["ParseStrict"], readers["ParseStrict12"] = ordered.ParseStrict, ordered.ParseStrict12
	readers["ParseAliased"], readers["ParseAliasedTextKeys"] = ordered.ParseAliased, ordered.ParseAliasedTextKeys
	readers["ParseStrictScalars"] = func(b []byte) (any, error) {
		v, _, err := ordered.ParseStrictScalars(b)
		return v, err
	}
	readers["LooseSwitches"] = func(b []byte) (any, error) {
		_, err := ordered.LooseSwitches(b)
		return nil, err
	}
	const want = "yaml: line 17: more than 16 lines begin with %TAG; write each tag out where it is used"
	for name, read := range readers {
		for _, end := range []string{"\n", "\r\n", "\r", "\u0085", "\u2028", "\u2029"} {
			if _, err := read(doc(16, end)); err != nil {
				t.Errorf("%s of 16 directives, each ended by %q: %v, want them read", name, end, err)
			}
			if _, err := read(doc(17, end)); err == nil || err.Error() != want {
				t.Errorf("%s of 17 directives, each ended by %q: %v, want %q", name, end, err, want)
			}
		}
		if _, err := read([]byte("a:\n" + strings.Repeat(" - \"%TAG\"\n", 40))); err != nil {
			t.Errorf("%s of 40 words %%TAG: %v, want them read", name, err)
		}
	}
}
