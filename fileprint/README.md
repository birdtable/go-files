# fileprint

`fileprint` keeps a fact read from files with the stats of those files, and says it still stands
only while none of them moves. A program that reads its settings, or asks a tool about a folder, on
every pass can keep the answer and read it again only once a file it came from changed, at the cost
of one stat a path. No process starts and no file's contents are read to ask.

It is a freshness check, not a trust check: on Windows a writer can keep a file's size and set its
time back, and the print then reads as before.

## Install

```sh
go get github.com/birdtable/go-files/fileprint@latest
```

The full API is on [pkg.go.dev](https://pkg.go.dev/github.com/birdtable/go-files/fileprint).

## How it works

A print is each path's stat, taken just after the fact was read: there or not, and for what is
there its size, modification time, mode and identity. A path that was not there is part of the
print too, so a file made where the read looked for one moves it. A stat that fails for another
reason than the path not being there moves it as well.

A file's time may tick in whole seconds, or coarser, so a file changed just before or during the
read may change again and keep its size and its time. A print of a file whose time is within
`Settle`, 2 seconds, of the read's start is not settled, and `Kept` never keeps a fact read with
one. On Unix that time is the later of the modification and change times, so a file written or
put in place during the read with an old time set, as rsync -t, tar, cp -p and touch -r set it, is
not settled either. On Windows, whose stat gives no change time, such a file may settle and its
stale fact be kept until the file next changes. cmd/go keeps the same window for the same reason.

## What it holds

| call | what it does |
|---|---|
| `Take(began, paths...)` | The print of `paths`, for a fact whose read began at `began`. Take it after the read, so a file changed during it is either seen changed or not settled. |
| `Settled()` | Whether every path's time is older than `Settle` before `began` and every path's stat answered. Only a settled print says a fact still stands. |
| `Moved()` | The first path that no longer reads as the print found it, and true; or "" and false. A print not settled has moved at its first unsettled path, and the zero `Print` has moved at "". |
| `Paths()` | The paths the print holds, in the order `Take` was given them. |
| `Kept[K, V]`, `Get(key, read)`, `Counts()` | Facts by key, each with its print. `Get` hands back the fact kept at `key` while its print has not moved, and otherwise calls `read`, handing it the moment its read began. A fact read with a print not settled is handed back and not kept, and a read that fails keeps nothing. `Counts` says how many `Get`s found their fact kept and how many read it. The zero value is ready, and it is safe for several goroutines. |

## Per system

| what the print holds | Linux | macOS | Windows | FreeBSD and the others |
|---|---|---|---|---|
| the look | `os.Stat`, which follows a link | the same | one handle opened on the path and closed, asking that a named pipe's server reached on the way may not act as the caller; no content is read | as Linux |
| size, modification time, mode | yes | yes | yes | yes |
| identity, so a file renamed over the path moves it | device and inode | device and inode | volume serial and file index | device and inode |
| change time, so a rewrite in place with the time set back moves it | yes | yes | no | yes |
| the time a print settles by | the later of the modification and change times | the same | the modification time | as Linux |

## What it imports

The standard library, and go-files' `internal/winapi` on Windows.
