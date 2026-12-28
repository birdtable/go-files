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
unmarshal, validate and canonicalize one JSON value and refuse a duplicate member name. It adds the
line: one record a line, the line named in every read error, the member named where one is refused,
a blank line refused, and the canonical line. The program configures the options handed to
`json.Marshal` and `json.Unmarshal`, whether a read refuses a line that is not canonical, and the
longest line a read takes. The line's form is fixed.

The canonical line is one JSON object in RFC 8785's form, as `jsontext.Value.Canonicalize` writes
it, with `\n` after it: no white space outside its strings, member names sorted by their UTF-16 code
units at every depth, so the bytes do not depend on the order of a struct's fields, and each number
in the form RFC 8785 gives an IEEE 754 double: the fewest digits that give the float64 nearest to
it, so digits past a float64's own are not kept, and `0.10000000000000000001` is written as `0.1`.
Writing an integer, with no point and no exponent, that this form would write with other digits, as
it writes most past ±2^53, is refused, and so is a number `ErrNumber` names. Strings take the
shortest escaping: `"`, `\` and the control characters below U+0020 are escaped, and nothing else,
so `<`, `>`, `&`, U+2028 and U+2029 are written as themselves. This form is the line's contract,
which a later version does not change.

## What it holds

| call | what it does |
|---|---|
| `Marshal(v, opts...)` | Answers `v` as one canonical line, its `\n` included, marshalled by `json.Marshal` with `opts`. It refuses a value that is not a JSON object with `ErrNotObject`, an object with a duplicate member name at any depth, from a `MarshalJSON` method or an inlined field, with `ErrDuplicateName`, and an integer the canonical form would write with other digits, an int64 of 2^63-1 among them, with `ErrInexactInteger`. It refuses with `ErrNumber` a number `ErrNumber`'s row below names, one past the largest float64, `1e400` among them, and one other than zero whose nearest float64 is 0, as `1e-400`. The last three are a `*MemberError`. After a duplicate name it marshals `v` once more, to find where the name stands. An option in `opts` that would allow a duplicate name or invalid UTF-8, or change the line's form or a number handed in as raw JSON, has no effect. |
| `NewWriter(w, opts...)`, `Write(v)` | Writes `Marshal`'s line for `v` to `w` in one call to its `Write`. A value `Marshal` refuses writes nothing, and the `Writer` goes on. After an error of `w`, every `Write` answers it again and writes nothing, so no line follows a line that may be cut short. |
| `NewReader(r, opts...)`, `Next(v)`, `Line()` | `Next` reads the next line into `v` by `json.Unmarshal`. It answers `io.EOF` after the last record, and every other error as a `*LineError` naming the 1-based line, with `errors.Is` and `errors.As` reaching its `Err`, though `errors.Is` never matches `io.EOF`, so a refused line is never taken for the end: a blank line or one of spaces, tabs and carriage returns alone, with `ErrBlankLine`; a carriage return outside a string, as a file with CRLF line ends has; anything that is not one valid JSON value, a trailing comma, a second value on the line and invalid UTF-8 among them, as `jsontext`'s `*SyntacticError`; a value that is not an object, with `ErrNotObject`; a duplicate member name at any depth, with `ErrDuplicateName`, which matches `jsontext.ErrDuplicateName` too; a line past `MaxLine`, with `ErrLineTooLong`; without `Canonical`, a number `ErrNumber`'s row below names, with `ErrNumber`, whatever `v` is; `json.Unmarshal`'s error; and the reader's. A last line with no `\n` is read as any other. After an error every `Next` answers it again and reads nothing more. Hand `Next` a new value for each record: `json.Unmarshal` merges a line into a map or struct that holds members already, so one the line does not name keeps the last record's. `Line` answers the line of the last record read, 0 before the first. |
| `ErrNumber` | The refusal, by `Marshal` and by `Next`, of a number written with a point or an exponent that has more than 800 digits before its point, or before its exponent where it has no point, whatever its value; and of one other than zero whose exponent has more than five digits, leading zeros aside. Digits after the point have no limit. `Marshal` also refuses with it a number a float64 cannot hold, as its row says; `Next` leaves that to `json.Unmarshal`. A whole number written with no point and no exponent never matches it. |
| `MemberError{Member, Err}` | The refusal of an object for one of its members: `errors.As` finds it in every error that matches `ErrDuplicateName`, `ErrInexactInteger`, `ErrNumber` or `ErrNotCanonical`, from `Next` and from `Marshal`. `Member` is the path of member names from the top of the line to that member, its own name last, each whole and unescaped, as the file or value has it: escape a name before you print it. The index of a list on the way is left out, so `{"a":[7,{"0":…}]}` leads to `a`, `0`, where `0` is a member's name. No value of the line is in it. It names the member written twice; the one that holds the number, itself or in a list, the first in the canonical order from `Marshal` and the first in the line from `Next`; or the first member out of order. It is empty where no one member is known: a line that is not canonical for its white space, a string, a number or its missing `\n`, and a value whose own `MarshalJSON` calls `json.Marshal` on what names a member twice. `Err` is the refusal, and the error's text is its text. |
| `Canonical()` | Makes a `Reader` refuse a line whose bytes are not its canonical form with `ErrNotCanonical`: white space outside its strings, members out of order, a string escaped in a longer form than the shortest, a number in another form than RFC 8785's, `1.0` or `1e2` among them, or a last line with no `\n`. A line it takes is written again with the same bytes. Member order is checked first, in one pass over the line, and the first name out of order is refused there, naming the byte where it ends. Only a line in order goes on to `Canonicalize`, which copies each object out of order at every depth, so on a line of deep objects out of order its work would be the depth times the line's length. |
| `MaxLine(n)` | Makes a `Reader` refuse a line of more than `n` bytes, its `\n` not counted, with `ErrLineTooLong`, having read no more of it than `n` bytes and its buffer. With `n` of 0 or less every line is refused. Without it, the longest line is 16 MiB. |
| `Decode(opts...)` | Hands `opts` to `json.Unmarshal` for each record, as `json.RejectUnknownMembers(true)` to refuse a field the type does not hold. An option that would allow a duplicate name or invalid UTF-8 has no effect. |

## Per system

| call | Linux | macOS | Windows | FreeBSD and the others |
|---|---|---|---|---|
| every call | the same on every system: it makes no system call | the same | the same | the same |

## What it imports

The standard library alone.
