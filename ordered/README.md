# ordered

`ordered` holds a YAML document as values that keep their key order and source lines, reads it
strictly, and writes it as JSON or as YAML.

`github.com/birdtable/go-files/ordered` is a module of its own beside `github.com/birdtable/go-files`:
neither requires the other, and its tags are `ordered/vX.Y.Z`.

## Install

```sh
go get github.com/birdtable/go-files/ordered@latest
```

```go
func ExampleParseStrict() {
	v, err := ordered.ParseStrict([]byte("name: till\nopen: yes\nports: [80, 443]\n"))
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(ordered.JSON(v, -1))
	fmt.Println("ports is on line", ordered.LineAt(v, []string{"ports"}))

	_, err = ordered.ParseStrict([]byte("name: till\nname: kiosk\n"))
	if refused, ok := errors.AsType[*ordered.SyntaxError](err); ok {
		fmt.Println(refused.Detail)
	}
	// Output:
	// {"name": "till", "open": true, "ports": [80, 443]}
	// ports is on line 3
	// line 2: the key name is written again, first at line 1
}
```

The full API is on [pkg.go.dev](https://pkg.go.dev/github.com/birdtable/go-files/ordered).

## How it works

Built on [`go.yaml.in/yaml/v3`](https://pkg.go.dev/go.yaml.in/yaml/v3), which parses the document
into nodes. It adds the values: each mapping a `*Map` that keeps its keys in the order written, with
the line of each, each plain scalar read by a stated version of YAML, and the refusals below, each a
`*SyntaxError` that matches `ErrSyntax` and names its line where it is known. The program chooses the
reader. The limits are fixed: a document nested past 200 levels is refused by every reader, and what aliases
expand to is held to the larger of 64 KiB and six nodes and scalar bytes for each byte of the
document, so a short document never makes a long parse.

## Which reader

| call | plain scalars | anchor and alias | explicit tag | a key written twice |
|---|---|---|---|---|
| `ParseStrict` | YAML 1.1: `yes` is true, `010` is eight, a date is a `Timestamp` | refused | refused | refused, with both lines |
| `ParseStrict12` | YAML 1.2's core schema: `yes` is text, `010` is ten, a date is its text | refused | refused | refused, with both lines |
| `ParseStrictScalars` | `ParseStrict`'s value, and beside it every scalar with its line and both readings | refused | refused | refused, with both lines |
| `ParseAliased` | YAML 1.1 | read, within the budget | refused | refused, with both lines |
| `ParseAliasedTextKeys` | YAML 1.1, and a key is its text, so `on` is a key | read, within the budget | refused | refused, with both lines |
| `ParseYAML` | YAML 1.1 | read, within the budget | a core tag is read, any other refused | the last is kept, and `Map.Repeats` lists it |
| `ParseTextKeys` | YAML 1.1, and a key is its text, as GitHub reads a workflow | read, within the budget | a core tag is read, any other refused | the last is kept, and `Map.Repeats` lists it |

A bare `!` is no explicit tag: each reader reads the scalar as if it had none, and `ParseStrictScalars`
reports it, as the scalar's `Tag`.

Every reader refuses a merge key (`<<`), a second document, text that is not UTF-8, and a key that is
not a string. Where that key is a mapping or a list, the refusal names its kind alone, never what it
holds.

## What it writes

| call | what it does |
|---|---|
| `JSON(v, indent)` | Writes a value as JSON, its keys in their order, text outside ASCII as itself. With an indent below 0 it is one line. |
| `YAML(v)` | Writes a value as a block-style YAML document. A string is plain only where YAML 1.1 and YAML 1.2 both read that same string from it, so a loader of either version reads back what was written. |
| `Plain(v)` | Answers the value as the plain Go values a JSON Schema validator reads. |
| `Pointer(v, p)`, `PointerOf(keys...)` | Reads the value a JSON pointer (RFC 6901) points at, and writes a pointer. |
| `LineAt(v, path)` | Answers the source line of the value at a path of keys and list indexes. |
| `LooseSwitches(data, keys...)` | Lists each value under the named keys that YAML 1.1 reads as a boolean and that is not the plain word `true` or `false`. |

## Per system

Every call is the same on every system: it reads no file and makes no system call.

## What it imports

The standard library and `go.yaml.in/yaml/v3`. [`go-testkit`](https://github.com/birdtable/go-testkit)
is for its own tests only.

## Status

`ordered` is v0, so the API may still change between minor versions. Every change is listed in the
[CHANGELOG](CHANGELOG.md).
