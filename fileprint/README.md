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

A print is each path's stat: there or not, and for what is there its size, modification time,
mode and identity. A path that was not there is part of the print too, so a file made where the
read looked for one moves it. A stat that fails for another reason than the path not being there
moves it as well.

Each path is looked at twice: by `Begin`, just before the fact is read, and by `Take`, just after.
A print is settled only where every path read the same at both looks, and `Kept` never keeps a
fact read with a print that is not settled. So a file removed, made, renamed over the path or
written with its size or time changed during the read is not settled, and on Unix neither is one
whose folder, or a link on the way to it, was turned to another during the read, nor one written in
place with its size and time kept, by its change time. Each look sees the path as it is then, not
between: a path changed during the read and put back before the second look, with its size, times
and identity, reads the same at both. On Windows, whose stat gives no change time, a file written
in place during the read with its size kept and its time set back reads the same at both too, and
its stale fact may be kept until the file next changes.

A file's time may tick in whole seconds, or coarser, so a file changed just before the read may
change again after it and keep its size and its time. A print of a file whose time is within
`Settle`, 2 seconds, of the read's start is not settled either. On Unix that time is the later of
the modification and change times, so a file put in place just before the read with an old time
set, as rsync -t, tar, cp -p and touch -r set it, is not settled. The time is the file system's
clock and the read's start is this host's: on a mount whose server's clock runs behind this host's
by more than `Settle`, as an NFS or SMB server's may, a file changed just before `Begin` may
settle, and a second change inside its clock's tick, with its size kept, is not seen until the file
next changes. cmd/go keeps the same window for the same reason.

## What it holds

| call | what it does |
|---|---|
| `Begin(paths...)` | Notes the moment a read of a fact from `paths` begins and looks at each path. Call it just before the read. A relative path is held joined as text to the working folder, its links resolved, and is not cleaned: `link/..` is kept as the kernel reads it, so the print stands for the same file after a change of working folder. |
| `Take()` | The print of the paths `Begin` looked at, each looked at again. Call it just after the read: a path that reads otherwise than at `Begin` is not settled, nor one whose time is within `Settle` of the read's start. The zero `Look`'s is the zero `Print`. |
| `Settled()` | Whether every path read the same at `Begin` and at `Take`, every path's time is older than `Settle` before the read's start, and every path's stat answered. Only a settled print says a fact still stands. |
| `Moved()` | The first path that no longer reads as the print found it, and true; or "" and false. A print not settled has moved at its first unsettled path, and the zero `Print` has moved at "". |
| `Paths()` | The paths the print holds, in the order `Begin` was given them, a relative one joined to the working folder. |
| `Kept[K, V]`, `Get(key, read)`, `Counts()` | Facts by key, each with its print. `Get` hands back the fact kept at `key` while its print has not moved, and otherwise calls `read`, which calls `Begin` before it reads and hands back the `Take`. A fact read with a print not settled is handed back and not kept, and a read that fails keeps nothing. `Counts` says how many `Get`s found their fact kept and how many read it. The zero value is ready, and it is safe for several goroutines. |
| `MarshalBinary()`, `DecodePrint(b)` | The print as bytes, and those bytes read back, so a print can be kept beside its fact past the process that took it, as `keep` keeps it. The bytes are led by a version and the system they were written on, and `DecodePrint` refuses another of either, bytes cut short or with more past their end, and any bytes `MarshalBinary` would write otherwise, with `ErrEncoding` and the zero `Print`, which has moved. A print that is not settled, one holding a relative path, and on Windows every print, is written as one that has moved, and `DecodePrint` refuses a relative path. |

## Per system

| what the print holds | Linux | macOS | Windows | FreeBSD and the others |
|---|---|---|---|---|
| the look | `os.Stat`, which follows a link | the same | one handle opened on the path and closed, asking that a named pipe's server reached on the way may not act as the caller, for the file's attributes alone; another program's rename over the path with POSIX semantics goes over it, and one by MoveFileEx, as Go's `os.Rename` does, is refused with "Access is denied" for that moment, as NTFS refuses it over any open file; no content is read | as Linux |
| size, modification time, mode | yes | yes | yes | yes |
| identity, so a file renamed over the path moves it | device and inode | device and inode | volume serial and file index | device and inode |
| change time, so a rewrite in place with the time set back moves it | yes | yes | no | yes |
| a print written by `MarshalBinary` can read back as standing | yes | yes | no: its identity is not handed out by its stat, and it has no change time | yes |
| the time a print settles by | the later of the modification and change times | the same | the modification time | as Linux |

## What it imports

The standard library, and go-files' `internal/winapi` on Windows.
