package ordered_test

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/go-files/ordered"
)

// TestEachThingAnAliasStandsForCountsItsUnits: 65,536 units are read in a small document and 65,537 are
// refused at the line of the alias, by every reader that expands one, where a mapping counts 8, a list
// 4, a key 4 and its length, any other scalar 1 and its length, and an alias 1. A key that is an alias
// counts as the key it stands for.
//
// What it costs when this fails: a document within the budget is refused, or one past it is read.
func TestEachThingAnAliasStandsForCountsItsUnits(t *testing.T) {
	t.Parallel()
	const budget, items = 64 << 10, 100
	for name, c := range map[string]struct {
		item  string
		units int  // of the item, inside an alias
		first int  // of the item where it is written, outside every alias
		loose bool // an alias is a key
	}{
		"a mapping":                       {item: `{}`, units: 8},
		"a list":                          {item: `[]`, units: 4},
		"a key":                           {item: `{"":}`, units: 8 + 4 + 1},
		"a key's length":                  {item: `{"kkkkkkkkkk":}`, units: 8 + 4 + 10 + 1},
		"a key's length, no quotes":       {item: `{kkkkkkkkkk: }`, units: 8 + 4 + 10 + 1},
		"two keys":                        {item: `{a: , b: }`, units: 8 + 2*(4+1+1)},
		"an empty scalar":                 {item: `""`, units: 1},
		"a scalar's length":               {item: `sssss`, units: 1 + 5},
		"an alias of a scalar":            {item: `*s`, units: 1 + 1 + 1, first: 1 + 1},
		"a key that is an alias":          {item: `{*k : }`, units: 8 + 4 + 2 + 1, first: 4 + 2, loose: true},
		"a value that is an alias, a key": {item: `{k: *s}`, units: 8 + 4 + 1 + 1 + 1 + 1, first: 1 + 1},
	} {
		block := 4 + items*c.units
		aliases := (budget - items*c.first - 2) / block
		fill := budget - items*c.first - aliases*block - 1
		doc := func(fill int) []byte {
			return []byte("s: &s x\nk: &k kk\nf: &f " + strings.Repeat("f", fill) +
				"\na: &a [" + strings.Repeat(c.item+", ", items-1) + c.item + "]\nb: [" + strings.Repeat("*a, ", aliases) + "*f]\n")
		}
		if n := 6 * len(doc(fill+1)); n > budget {
			t.Fatalf("%s: the document's own budget is %d, want it under %d", name, n, budget)
		}
		readers := looseReaders()
		if !c.loose {
			maps.Copy(readers, aliasedReaders())
		}
		for reader, read := range readers {
			if _, err := read(doc(fill)); err != nil {
				t.Errorf("%s, %s: %d units: %v, want them read", reader, name, budget, err)
			}
			_, err := read(doc(fill + 1))
			se, ok := errors.AsType[*ordered.SyntaxError](err)
			if !ok || se.Line != 5 || !strings.Contains(se.Detail, "aliases expand to more than 65536 units") {
				t.Errorf("%s, %s: %d units: %v, want them refused at line 5", reader, name, budget+1, err)
			}
		}
	}
}

// TestAKeyThatIsAnAliasCountsOutsideEveryAlias: an alias that is a key in the document itself counts 4
// and the length of the key it stands for: 65 of 1,000 bytes are read, and the 66th is refused at its
// line.
//
// What it costs when this fails: a document within the budget is refused, or one past it is read.
func TestAKeyThatIsAnAliasCountsOutsideEveryAlias(t *testing.T) {
	t.Parallel()
	doc := func(n int) []byte {
		return []byte("k: &k " + strings.Repeat("k", 1000) + "\nm:\n" + strings.Repeat("- {*k : }\n", n))
	}
	for reader, read := range looseReaders() {
		if _, err := read(doc(65)); err != nil {
			t.Errorf("%s: 65 keys: %v, want them read", reader, err)
		}
		_, err := read(doc(66))
		if se, ok := errors.AsType[*ordered.SyntaxError](err); !ok || se.Line != 68 || !strings.Contains(se.Detail, "aliases expand to more than") {
			t.Errorf("%s: 66 keys: %v, want the last refused at line 68", reader, err)
		}
	}
}

// ciFile is a CI file of n jobs that share their environment, matrix and first steps.
func ciFile(n int) string {
	var b strings.Builder
	b.WriteString(`name: ci
"on": [push, pull_request]
env: &env
  CI: "true"
  GOFLAGS: -mod=readonly
  GOTOOLCHAIN: local
x-matrix: &matrix
  os: [ubuntu-latest, macos-latest, windows-latest]
  arch: [amd64, arm64]
x-checkout: &checkout
  uses: actions/checkout@v5
  with:
    fetch-depth: 0
    persist-credentials: false
x-go: &go
  uses: actions/setup-go@v6
  with:
    go-version-file: go.mod
    cache: true
x-cache: &cache
  uses: actions/cache@v4
  with:
    path: ~/.cache/tool
    key: tools-v1
jobs:
`)
	for i := range n {
		fmt.Fprintf(&b, `  job%d:
    runs-on: ubuntu-latest
    env: *env
    strategy:
      matrix: *matrix
    steps:
      - *checkout
      - *go
      - *cache
      - run: make job%d
`, i, i)
	}
	return b.String()
}

// composeFile is a compose file of n services that share their environment, health check, logging and
// deployment, each written out by an alias, as every reader refuses a merge key.
func composeFile(n int) string {
	var b strings.Builder
	b.WriteString(`x-env: &env
  TZ: UTC
  LOG_LEVEL: info
  DATABASE_URL: postgres://db:5432/app
x-health: &health
  test: [CMD, wget, -q, "http://localhost:8080/health"]
  interval: 30s
  timeout: 5s
  retries: 3
x-logging: &logging
  driver: json-file
  options:
    max-size: 10m
    max-file: "3"
x-deploy: &deploy
  restart_policy:
    condition: on-failure
  resources:
    limits:
      memory: 512M
services:
`)
	for i := range n {
		fmt.Fprintf(&b, `  app%d:
    image: registry.example/app%d:1.4
    environment: *env
    healthcheck: *health
    logging: *logging
    deploy: *deploy
    networks: [back]
`, i, i)
	}
	return b.String()
}

// TestWholeFilesOfManyAliasesAreRead: a CI file whose jobs share their environment, matrix and steps,
// and a compose file whose services share their blocks, are read by every reader that expands an
// alias, at 2, 20 and 400 entries, each alias as the block it stands for, and the largest counts at
// most half of its budget.
//
// What it costs when this fails: a file a project keeps its shared blocks in is refused.
func TestWholeFilesOfManyAliasesAreRead(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		file    func(int) string
		entries string
		shared  map[string][]string // the block's key, and the path to it in an entry
	}{
		"a CI file": {ciFile, "jobs", map[string][]string{"env": {"env"}, "x-matrix": {"strategy", "matrix"}}},
		"a compose file": {composeFile, "services", map[string][]string{
			"x-env": {"environment"}, "x-health": {"healthcheck"}, "x-logging": {"logging"}, "x-deploy": {"deploy"},
		}},
	} {
		readers := looseReaders()
		maps.Copy(readers, aliasedReaders())
		for _, n := range []int{2, 20, 400} {
			for reader, read := range readers {
				v, err := read([]byte(c.file(n)))
				if err != nil {
					t.Errorf("%s of %s, %d entries: %v", reader, name, n, err)
					continue
				}
				doc := v.(*ordered.Map)
				entries := doc.Sub(c.entries)
				if entries.Len() != n {
					t.Errorf("%s of %s: %d entries, want %d", reader, name, entries.Len(), n)
				}
				for _, entry := range entries.Keys() {
					for block, path := range c.shared {
						at := entries.Sub(entry)
						for _, k := range path {
							at = at.Sub(k)
						}
						if got, want := ordered.JSON(at, -1), ordered.JSON(doc.Sub(block), -1); got != want {
							t.Errorf("%s of %s: %s of %s is %s, want %s", reader, name, block, entry, got, want)
						}
					}
				}
			}
		}
		_, spent, budget, err := ordered.ParseYAMLSpent([]byte(c.file(400)))
		if err != nil || spent == 0 || spent > budget/2 {
			t.Errorf("%s of 400 entries counts %d of %d, %v; want some, and at most half", name, spent, budget, err)
		}
	}
}

// TestAMapAnswersTheSameForAnyNumberOfKeys: a Map of 0, 1, 7, 8, 9, 10 and 100 keys, set by a program
// or read from a document, has its keys in their order, each with its value and line, and no other. A
// key written again keeps its place, has its last value and line, and is in Repeats where a document
// wrote it.
//
// What it costs when this fails: a key of a mapping of some size is not answered as it was written.
func TestAMapAnswersTheSameForAnyNumberOfKeys(t *testing.T) {
	t.Parallel()
	for _, n := range []int{0, 1, 7, 8, 9, 10, 100} {
		set := ordered.NewMap(1)
		var doc strings.Builder
		var keys []string
		write := func(k, v string, line int) {
			set.Set(k, v, line)
			fmt.Fprintf(&doc, "%s: %s\n", k, v)
		}
		for i := range n {
			keys = append(keys, fmt.Sprintf("k%d", i))
			write(keys[i], fmt.Sprintf("v%d", i), i+1)
		}
		check := func(when string, m *ordered.Map, val func(i int) (string, int)) {
			if !slices.Equal(m.Keys(), keys) || m.Len() != n {
				t.Errorf("%d keys, %s: the keys are %q, %d of them", n, when, m.Keys(), m.Len())
			}
			var json []string
			for i, k := range keys {
				v, line := val(i)
				got, ok := m.Get(k)
				if !ok || got != v || m.Val(k) != v || m.Str(k) != v || m.ValOr(k, "d") != v || !m.Truthy(k) || m.KeyLine(k) != line {
					t.Errorf("%d keys, %s: %s is %v, %v at line %d, want %s at line %d", n, when, k, got, ok, m.KeyLine(k), v, line)
				}
				json = append(json, fmt.Sprintf("%q: %q", k, v))
			}
			if got, want := ordered.JSON(m, -1), "{"+strings.Join(json, ", ")+"}"; got != want {
				t.Errorf("%d keys, %s: JSON is %s, want %s", n, when, got, want)
			}
			if got, ok := m.Get("absent"); ok || got != nil || m.KeyLine("absent") != 0 || m.ValOr("absent", "d") != "d" {
				t.Errorf("%d keys, %s: an absent key is %v, %v", n, when, got, ok)
			}
		}
		read := func() *ordered.Map {
			v, err := ordered.ParseYAML([]byte(doc.String()))
			if err != nil {
				t.Fatalf("%d keys: %v", n, err)
			}
			if m, ok := v.(*ordered.Map); ok {
				return m
			}
			return ordered.NewMap(1) // the empty document is nil
		}
		once := func(i int) (string, int) { return fmt.Sprintf("v%d", i), i + 1 }
		check("set", set, once)
		m := read()
		check("read", m, once)
		if len(m.Repeats()) != 0 {
			t.Errorf("%d keys, read: Repeats is %v, want none", n, m.Repeats())
		}
		if n == 0 {
			continue
		}

		write(keys[0], "again", n+1)
		write(keys[n-1], "last", n+2)
		twice := func(i int) (string, int) {
			switch i {
			case n - 1:
				return "last", n + 2
			case 0:
				return "again", n + 1
			default:
				return once(i)
			}
		}
		check("set again", set, twice)
		m = read()
		check("read again", m, twice)
		want := []ordered.Repeat{{Key: keys[0], First: 1, Again: n + 1}, {Key: keys[n-1], First: n, Again: n + 2}}
		if n == 1 {
			want[1].First = 2
		}
		if !slices.Equal(m.Repeats(), want) {
			t.Errorf("%d keys, read again: Repeats is %v, want %v", n, m.Repeats(), want)
		}
	}
}
