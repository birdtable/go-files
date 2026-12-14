# splice

`splice` replaces what stands between two marker lines of a text with a block, and keeps both
marker lines and every other byte. It is a pure function over bytes: it reads and writes no file,
so the caller reads the file, splices it and writes it back, with [`write`](../write/README.md) or
as it likes. It imports the standard library alone, so a program built for wasip1 with the
standard library only can take it.

## Install

```sh
go get github.com/birdtable/go-files/splice@latest
```

The full API is on [pkg.go.dev](https://pkg.go.dev/github.com/birdtable/go-files/splice).

## How it works

Built on the common practice of a generated section kept between a pair of marker lines in a
hand-written file, as many generators keep one, and on the standard library alone. It
adds the refusals a hand-edited file needs: a marker missing, standing twice or out of order is
refused, never guessed at, and every byte outside the markers is kept. The program configures the
two markers and the block, and reads and writes the file itself.

## What it holds

| call | what it does |
|---|---|
| `Splice(text, begin, end, block)` | Answers `text` with what stands between the begin line and the end line replaced by `block`. A line is a marker when it equals the marker once its `\n`, one trailing `\r` and its leading spaces and tabs are taken off. Every byte outside the markers is kept, and `text` is never changed. Each block line with something besides white space is written after the begin line's indent; a line of white space alone is written as it is. A `\n` is added after a last block line that has none, so the answer splices again. It refuses with `ErrNoMarker` when either marker has no line, `ErrMarkerTwice` when either has two or more, and `ErrMarkerOrder` when the end is not after the begin, so a begin equal to end is always refused. Each refusal is a plain value that names no file. |
| `Slots(text, overrides)` | Answers `text` with each named slot's lines replaced by its override, and the spans where each slot's lines lie in the answer, each with its begin line's indent, byte for byte. A slot is a begin line, `# slot <name> begin`, its lines and an end line, `# slot <name> end`, the name with no space or tab; a slot line is found indented, ending in `\r\n` or with trailing spaces and tabs. A slot `overrides` names holds the override, each line with something besides white space after the begin line's indent, as `Splice` writes a block; one it does not name keeps its lines. The slot lines are taken out, and every other byte is kept. It refuses with a `*SlotError` naming the line and the slot: an end line with no open slot of its name, and an override whose name no slot has (line 0), with `ErrSlotUnknown`; a name begun twice, with `ErrSlotTwice`; and a slot with no end before the text ends or another slot begins, with `ErrSlotUnclosed`. `text` is never changed. |

## Per system

| call | Linux | macOS | Windows | FreeBSD and the others |
|---|---|---|---|---|
| `Slots` | the same on every system: it makes no system call | the same | the same | the same, wasip1 included |
| `Splice` | the same on every system: it makes no system call | the same | the same | the same, wasip1 included |
