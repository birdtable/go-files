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
reader. The limits are fixed, and each bounds one thing:

- What aliases expand to is held to the larger of 65,536 units and six for each byte of the document.
  Each time an alias stands for a value, a mapping in it counts 8 units, a list 4, each key 4 and its
  length in bytes, any other scalar 1 and its length, and an alias in it 1.
- A value under more than 200 open mappings and lists is refused by every reader and by
  `LooseSwitches`, before the parse. Through its aliases a value is held to the same 200 after it.
- A document with more than 16 lines that begin with `%TAG` is refused before the parse, and so is one
  where a line that begins with `%TAG` has more than 256 bytes.

Nothing here limits the bytes the parser is given: a program that reads documents it did not write
sets that limit itself, before it calls a reader.

## Which reader

| call | plain scalars | anchor and alias | explicit tag | a key written twice |
|---|---|---|---|---|
| `ParseStrict` | YAML 1.1: `yes` is true, `010` is eight, a date is a `Timestamp` | refused | refused | refused, with both lines |
| `ParseStrict12` | YAML 1.2's core schema: `yes` is text, `010` is ten, a date is its text | refused | refused | refused, with both lines |
| `ParseStrictScalars` | `ParseStrict`'s value, and beside it every scalar with its line and both readings | refused | refused | refused, with both lines |
| `ParseAliased` | YAML 1.1 | read as a value, within the budget; an alias as a key is refused | refused | refused, with both lines |
| `ParseAliasedTextKeys` | YAML 1.1, and a key is its text, so `on` is a key | read as a value, within the budget; an alias as a key is refused | refused | refused, with both lines |
| `ParseYAML` | YAML 1.1 | read, within the budget | a core tag is read, any other refused | the last is kept, and `Map.Repeats` lists it |
| `ParseTextKeys` | YAML 1.1, and a key is its text, as GitHub reads a workflow | read, within the budget | a core tag is read, any other refused | the last is kept, and `Map.Repeats` lists it |

A core tag is read on a value of its own kind and refused on another: `!!int 12` is read and
`!!int abc` is not, `!!map` stands on a mapping alone, and `!!float` takes a whole number as the float
it is.

A number that does not fit is refused with its line: one past int64 or float64 by the YAML 1.1
readers, and one past float64 by `ParseStrict12`, which reads a whole number past int64 as the float
nearest to it. In every reader a number with more than 800 digits before its point is refused too, and
so is one other than zero whose exponent has more than five digits with no minus before them, both even
where the value is in range. The zeros a number or its exponent starts with are not counted.

A bare `!` is no explicit tag: each reader reads the scalar as if it had none, and `ParseStrictScalars`
reports it, as the scalar's `Tag`.

Every reader refuses a merge key (`<<`), a second document, text that is not UTF-8, and a key that is
not a string. Where that key is a mapping or a list, the refusal names its kind alone, never what it
holds. Every reader, and `LooseSwitches`, also refuses a `?` in a list in brackets with the `]` right
after it, as `[? ]`, though YAML 1.2.2 allows it. The refusal comes before the parse and names the line.

## What it writes

| call | what it does |
|---|---|
| `JSON(v, indent)` | Writes a value as JSON, its keys in their order, text outside ASCII as itself. With an indent below 0 it is one line. |
| `YAML(v)` | Writes a value as a block-style YAML document. A string is plain only where YAML 1.1 and YAML 1.2 both read that same string from it, so a loader of either version reads back what was written. A `Timestamp` is written in quotes, and reads back as text. |
| `Plain(v)` | Answers the value as the plain Go values a JSON Schema validator reads. |
| `Pointer(v, p)`, `PointerOf(keys...)` | Reads the value a JSON pointer (RFC 6901) points at, and writes a pointer. |
| `LineAt(v, path)` | Answers the source line of the value at a path of keys and list indexes. A line ends at `\n`, `\r\n`, a lone `\r`, NEL, LS and PS, as the parser counts them. |
| `LooseSwitches(data, keys...)` | Lists each value under the named keys that YAML 1.1 reads as a boolean and that is not the plain word `true` or `false`. |

## Per system

Every call is the same on every system: it reads no file and makes no system call.

## What it imports

The standard library and `go.yaml.in/yaml/v3`. [`go-testkit`](https://github.com/birdtable/go-testkit)
is for its own tests only.

## Status

`ordered` is v0, so the API may still change between minor versions. Every change is listed in the
[CHANGELOG](CHANGELOG.md).
