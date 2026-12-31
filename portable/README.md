# portable

`portable` says whether a file name means one file, and the same one, on every system, and gives the
key two names share where a folder reads them as one. It is a pure function over a string: it opens
no file and makes no system call, so a program built for WebAssembly can take it. The program opens
the file itself, with [`confine`](../confine/README.md) or as it likes.

## Install

```sh
go get github.com/birdtable/go-files/portable@latest
```

The full API is on [pkg.go.dev](https://pkg.go.dev/github.com/birdtable/go-files/portable).

## How it works

Built on `golang.org/x/text/unicode/norm` for the composed and decomposed forms, and on go-git's
rules for `.git`, its 8.3 short name and the HFS+ ignorable code points (Apache-2.0; `NOTICE` names
it). It adds the characters and names Windows reserves, the length, and the key. The strictest rule
of any system holds on every host, so a name's answer does not change with the system that asks.
[`confine.Portable`](../confine/README.md) is this call, with the same key and the same error.

## What it holds

| call | what it does |
|---|---|
| `Name(name)` | Answers the key of `name`, one name in a folder; a path is checked a name at a time. The key is the name decomposed, folded a character at a time and composed again, so `Makefile` and `makefile` have one key, and so do `café` composed and `cafe` with a combining acute. It refuses, with no key and an error matching `fs.ErrInvalid` that says why: an empty name, `.`, `..`, a name that is not UTF-8 or is over 255 bytes; a control character and any of `/ \ : * ? " < > \|`; a trailing dot or space; a name Windows keeps for a device (`CON`, `NUL.txt`, `COM1`, `LPT¹`, `CONIN$`); an 8.3 short name (`GIT~1`); a format character; a default-ignorable character, which shows as nothing; a character whose full case folding is several (`İ`, `ﬁ`, `ᾳ`), but for `ß` and `ẞ`; `.git` in any case; and a name whose composed or decomposed form one of these rules refuses, as `≮`. |

It looks at no folder. Two names with one key are one name in a folder that folds case, and two in a
folder that does not: `confine.Collide` and `confine.Folds` ask the folder which it is. A folder that
folds the compatibility forms, as a ZFS dataset made with `normalization=formKC`, reads some names
with two keys as one.

## Per system

| call | Linux | macOS | Windows | FreeBSD and the others |
|---|---|---|---|---|
| `Name` | the same on every system: it makes no system call | the same | the same | the same; for `wasip1` on wasm CI builds it and does not test it |
