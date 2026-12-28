# Changelog

What each release of go-files/ordered changed. Made by changie from the files in ordered/.changes/unreleased.


## v0.1.0 (2026-12-28)

v0.1.0 is the first release of `github.com/birdtable/go-files/ordered`, a module of its own beside go-files, with its own tags, `ordered/vX.Y.Z`. Neither module requires the other.

### Added

- Readers of a YAML document as values that keep key order and source lines. `ParseStrict` and `ParseStrict12` refuse an anchor, an alias, an explicit tag and a key written twice, and read a plain scalar by YAML 1.1 and by YAML 1.2's core schema. `ParseStrictScalars` gives beside `ParseStrict`'s value every scalar with its line and both readings. `ParseAliased` and `ParseAliasedTextKeys` read an alias as a value, within a budget, and refuse every alias used as a key, a tag and a key written twice. `ParseYAML` and `ParseTextKeys` read aliases and core tags, keep the last of a key written twice, through an alias too, and list it in `Map.Repeats`. They refuse a core tag on a value of another kind, and any other tag, on a mapping and a list too. Every reader, and `LooseSwitches`, refuses before the parse a document with more than 16 lines that begin with `%TAG`, one where a line that begins with `%TAG` has more than 256 bytes, one with a value under more than 200 open mappings and lists, and one where a list in brackets has a `?` with the `]` right after it, as `[? ]`, though YAML 1.2.2 allows that.
- `SyntaxError`, the error of every refusal, which matches `ErrSyntax` and names its line where it is known. A key that is a mapping or a list is refused by its kind alone, never by what it holds. A whole number that int64 can't hold is refused, in base 60 too; only `ParseStrict12` reads one, as the float nearest to it, and its schema has no base 60. A number that float64 can't hold is refused by every reader, and so are a number with more than 800 digits before its point and one other than zero whose exponent has more than five digits with no minus before them, both even where the value is in range; the refusal has its line.
- `Map`, `Timestamp` and the writers `JSON` and `YAML`. `YAML` writes a string plain only where YAML 1.1 and YAML 1.2 both read that same string from it. A `Timestamp` is written in quotes and reads back as text.
- `Plain`, the value as plain Go values, `Pointer` and `PointerOf` for JSON pointers (RFC 6901), `LineAt` for a value's source line, and `LooseSwitches`, which lists each value under the keys named that YAML 1.1 reads as a boolean and that is not `true` or `false`, with a key or a value an alias writes taken as the word it stands for.

### API

The first release: every exported name is new. `api/marks.txt` marks none, so each may still change before v1. The surface is the same on darwin, linux and windows. `api/contract.txt` holds 51 promises, each named by the test that proves it on every system.

### Size

2,456 non-test Go lines, counted as go-files' `task size` counts, the ceiling it is held to from here.

go.mod: go 1.27.4 with `toolchain go1.27.5`. It requires `go.yaml.in/yaml/v3` v3.0.6, and `github.com/birdtable/go-testkit` v0.3.1 for its tests alone.

Where the checks ran: Linux, macOS and Windows in CI on the last pull request, and `task ordered` at the tag; the run ids are in Tag check: The proved runs. Lint runs on Linux alone, for every system it names. macOS on amd64 and Linux on 386 and arm are built or vetted and not tested.
