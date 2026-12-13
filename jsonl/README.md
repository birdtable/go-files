# jsonl

`jsonl` reads and writes JSON lines: one JSON object a line, each ended by `\n`, in a canonical
form whose bytes round-trip. A file of records a program writes, reads and writes again changes by
no byte the program did not change, and a line that is not one record, a name twice in one object
among them, is refused by its line number, never guessed at.

## Install

```sh
go get github.com/birdtable/go-files/jsonl@latest
```

The full API is on [pkg.go.dev](https://pkg.go.dev/github.com/birdtable/go-files/jsonl).

## How it works

Built on the standard library's `encoding/json/v2` and `encoding/json/jsontext`, which marshal,
unmarshal and validate one JSON value and refuse a duplicate member name. It adds the line: one
record a line, the line named in every read error, a blank line refused, and the canonical line.
The program configures the options handed to `json.Marshal` and `json.Unmarshal`, whether a read
refuses a line that is not canonical, and the longest line a read takes. The line's form is fixed.

The canonical line is one JSON object with no white space outside its strings and `\n` after it.
Member names are sorted by their UTF-8 bytes at every depth, so the bytes do not depend on the
order of a struct's fields; this is not RFC 8785's order, which sorts by UTF-16 code units. Numbers
keep the bytes they are given, as Go marshals them, with no RFC 8785 rewrite, so an int64 past
2^53 is kept exact. Strings take `jsontext`'s shortest escaping: `"`, `\` and the control
characters below U+0020 are escaped, and nothing else, so `<`, `>`, `&`, U+2028 and U+2029 are
written as themselves. The order of names and this escaping are the line's contract, which a later
version does not change.

## What it holds

| call | what it does |
|---|---|
| `Marshal(v, opts...)` | Answers `v` as one canonical line, its `\n` included, marshalled by `json.Marshal` with `opts` and then `json.Deterministic`. It refuses a value that is not a JSON object with `ErrNotObject`, and an object with a duplicate member name at any depth, from a `MarshalJSON` method or an inlined field, with `ErrDuplicateName`. An option in `opts` that would allow a duplicate name or invalid UTF-8, or change the line's white space, has no effect. |
| `NewWriter(w, opts...)`, `Write(v)` | Writes `Marshal`'s line for `v` to `w` in one call to its `Write`. A value `Marshal` refuses writes nothing, and the `Writer` goes on. After an error of `w`, every `Write` answers it again and writes nothing, so no line follows a line that may be cut short. |
| `NewReader(r, opts...)`, `Next(v)`, `Line()` | `Next` reads the next line into `v` by `json.Unmarshal`. It answers `io.EOF` after the last record, and every other error as a `*LineError` naming the 1-based line, with `errors.Is` reaching its `Err`: a blank line or one of spaces, tabs and carriage returns alone, with `ErrBlankLine`; a carriage return outside a string, as a file with CRLF line ends has; anything that is not one valid JSON value, a trailing comma, a second value on the line and invalid UTF-8 among them, as `jsontext`'s `*SyntacticError`; a value that is not an object, with `ErrNotObject`; a duplicate member name at any depth, with `ErrDuplicateName`, which matches `jsontext.ErrDuplicateName` too; a line past `MaxLine`, with `ErrLineTooLong`; `json.Unmarshal`'s error; and the reader's. A last line with no `\n` is read as any other. After an error every `Next` answers it again and reads nothing more. `Line` answers the line of the last record read, 0 before the first. |
| `Canonical()` | Makes a `Reader` refuse a line whose bytes are not its canonical form with `ErrNotCanonical`: white space outside its strings, members out of order, a string escaped in a longer form than the shortest, or a last line with no `\n`. |
| `MaxLine(n)` | Makes a `Reader` refuse a line of more than `n` bytes, its `\n` not counted, with `ErrLineTooLong`, having read no more of it than `n` bytes and its buffer. With `n` of 0 or less every line is refused. Without it, the longest line is 16 MiB. |
| `Decode(opts...)` | Hands `opts` to `json.Unmarshal` for each record, as `json.RejectUnknownMembers(true)` to refuse a field the type does not hold. An option that would allow a duplicate name or invalid UTF-8 has no effect. |

## Per system

| call | Linux | macOS | Windows | FreeBSD and the others |
|---|---|---|---|---|
| every call | the same on every system: it makes no system call | the same | the same | the same |

## What it imports

The standard library alone.
