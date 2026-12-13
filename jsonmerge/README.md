# jsonmerge

`jsonmerge` merges a project's JSON into a preset's: objects member by member with the project
winning, a list the caller names element by element on a member it names, and the preset's member
order kept. It is a pure function over bytes: it reads and writes no file, so the caller reads the
two files, merges them and writes the answer, with [`write`](../write/README.md) or as it likes.

## Install

```sh
go get github.com/birdtable/go-files/jsonmerge@latest
```

The full API is on [pkg.go.dev](https://pkg.go.dev/github.com/birdtable/go-files/jsonmerge).

## How it works

Built on the standard library's `encoding/json/jsontext`, which reads both inputs token by token in
their own order, never sorting them, and refuses a duplicate member name and invalid UTF-8. It adds
the merge, the keyed list, and the refusals a hand-edited file needs, each naming the input and the
place by its RFC 6901 pointer, never guessed at. RFC 7386's merge patch replaces a list whole, and
a map loses the order, so neither fits a config a person reads. The program configures which lists
are keyed and by which member, and reads and writes the files itself. A file must be saved without a
byte order mark, which PowerShell 5.1 writes by default: jsontext refuses one as a syntax error.

## What it holds

| call | what it does |
|---|---|
| `Merge(preset, project, listKeys)` | Answers `preset` with `project` merged into it, as compact JSON ended by `\n`. Objects merge member by member: a member in both is the two merged, one in either alone is taken as it is, and the project wins at every scalar, `null` included. The preset's members keep its order, and members the project adds follow in the project's order. A list whose RFC 6901 pointer `listKeys` names is keyed by the member it maps to: each element is an object whose key member is a string, the preset's elements are merged with the project's of the same key in the preset's order, and the project's elements with a new key follow in its order. Every other list is the project's, whole. In a `listKeys` pointer each list index is written `*`, so `/rules/*/tags` names the tags list of each element of `/rules`, and an object member named `*` reads as one too; the top-level value is `""`. Each refusal is an `*Error` naming the input, `preset`, `project`, or `""` for a clash between them, and the pointer: an input that is not one JSON value, with `ErrNotOneValue` or `jsontext`'s `*SyntacticError`; a member name twice in one object, with `ErrDuplicateName`, which is `jsontext.ErrDuplicateName`; a keyed place that is not a list, with `ErrNotList`; an element that is not an object with a string key, with `ErrNoKey`; a key twice in one list, with `ErrDuplicateKey`; and an object or a list in one input where the other holds another kind, with `ErrKindClash` and the preset's pointer, `null` included: unlike RFC 7386's merge patch, a `null` never deletes a preset's member. The inputs are never changed. |

## Per system

| call | Linux | macOS | Windows | FreeBSD and the others |
|---|---|---|---|---|
| `Merge` | the same on every system: it makes no system call | the same | the same | the same |

## What it imports

The standard library alone.
