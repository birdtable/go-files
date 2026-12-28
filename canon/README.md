# canon

`canon` writes a JSON value in one form, RFC 8785's, so the same value gives the same bytes on every
run and every machine, and reads JSON anyone wrote, refusing what two readers could read two ways.
Use it for a document a program signs, hashes or compares.

## Install

```sh
go get github.com/birdtable/go-files/canon@latest
```

The full API is on [pkg.go.dev](https://pkg.go.dev/github.com/birdtable/go-files/canon).

## How it works

A value is built from seven types: `Null`, `Bool`, `Int`, `Float`, `String`, `Array` and `Object`. No
struct is marshalled and no tag is read, so what is written is what the program put there.

`Encode` checks the value against the limits below and hands it to `Value.Canonicalize` of the
standard library's `encoding/json/jsontext`, which writes RFC 8785, the JSON Canonicalization Scheme:
keys sorted by their UTF-16 code units, numbers as ECMAScript writes a binary64, the shortest string
escapes, no white space. canon writes none of those bytes itself, and any other implementation of the
RFC gives the same ones.

`Decode` is a reader of its own, since a refusal says where it stands. It takes RFC 8259 JSON, with
its keys in any order and white space wherever JSON allows it.

For a file of records, one object a line, read into structs, use
[`jsonl`](https://pkg.go.dev/github.com/birdtable/go-files/jsonl).

## What it holds

| call | what it does |
|---|---|
| `Encode(v, layout)` | Answers `v` in one of three layouts, which differ only in white space outside strings: `Canonical`, RFC 8785's bytes exactly, the ones to sign or hash; `Line`, the same with one `\n` after them; and `Document`, for a file a person reads, indented by two spaces with one `\n` at the end. It refuses a nil `Value` (`NilValue`; a JSON null is `Null{}`), text or a key that is not UTF-8 (`BadUTF8`), NaN and the infinities (`NotFinite`), a number past ±`MaxSafe` (`TooLarge`), a value nested deeper than `MaxDepth`, one that holds itself among them (`TooDeep`), and a type or a layout that is not canon's (`Misuse`). |
| `Decode(b)` | Reads `b` as one value. It refuses anything but one JSON value with white space around it, a byte order mark among it (`BadSyntax`); bytes that are not UTF-8 and an escape naming half a surrogate pair (`BadUTF8`); an object that names one key twice, however the key is escaped (`DuplicateKey`); a number whose nearest binary64 is past ±`MaxSafe` (`TooLarge`), and one other than zero that a binary64 would read as 0 (`Underflow`); a number other than zero whose exponent has more than five digits, leading zeros aside, even where its value is in range (`Underflow` after a minus, else `TooLarge`); any other number written with more than 800 digits before its point, even where its value is in range (`TooLarge`); and nesting deeper than `MaxDepth` (`TooDeep`). A whole number is an `Int` whatever its spelling, `1.0` and `1e0` among them, and any other a `Float`. It sets no limit on the length of `b`: bound it before the call. |
| `MaxSafe`, `MaxDepth` | 2^53 - 1, the largest whole number a binary64 holds with every one below it, and 512 arrays and objects, the outermost counted. Hold a larger number as a `String`. |
| `Error{Kind, Offset, Path, Detail}` | Every refusal, as an `*Error`, which `errors.As` finds. Switch on `Kind`, never on the text. `Offset` is the byte `Decode` stopped at, and -1 for the others. `Path` is the JSON Pointer of the place `Encode` refused, and empty for the others. `Detail` may quote up to 64 bytes of a key, an id, a string or a number, and the error's text holds `Detail` and, where `Encode` refused, `Path` with its keys whole: do not log the text, or either field, for a document that holds a secret. |
| `Compare(a, b)`, `SortedKeys(m)` | The order `Encode` writes keys in, UTF-16 code units, for a program that prints a map in that order. For UTF-8 text it parts from Go's own order of strings only at characters past U+FFFF. Strings that are not UTF-8 have one settled order as well. |
| `SortByID(s, id)` | Sorts a slice by the id of each element, in `Compare`'s order, and refuses an id that stands twice (`DuplicateID`), since the order of those two would not be settled. |

canon does not normalize Unicode, as RFC 8785 does not: a composed and a decomposed accent are two
strings with two encodings.

## Per system

| call | Linux | macOS | Windows | FreeBSD and the others |
|---|---|---|---|---|
| every call | the same on every system: it makes no system call | the same | the same | the same |

## What it imports

The standard library alone.
