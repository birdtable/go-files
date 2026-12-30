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

Each path is looked at twice: first by `Begin`, just before the fact is read, or by `Add`, as the
read finds the path and before it opens it; and again by `Take`, just after the read. A print is
settled only where it holds a path and every path read the same at both looks, and `Kept` never keeps a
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

### Paths found during the read

A read that follows an include or walks a folder learns its paths as it goes. It calls `Begin` with
the paths it knows, or none, and `Add` with each path it finds, before it opens it. The package's
example of `Look.Add` shows one that reads a list and then each file the list names.

A read that lists a folder adds the folder itself before it lists it, and a walk each folder it
lists. The prints of the files it found say nothing of one made there later: only the folder's own
print moves then, as its time does when an entry in it is made, removed or renamed. A FAT volume on
Windows keeps a folder's time as it was when its entries change, so there no print sees a file made
in a folder that was listed.

`Add` cannot see what happened before it was called. A path added only after it was read has both its
looks after the read, and reads the same at both where, during the read, its file was removed; or a
folder above it, or a link on the way to it, was turned to another that holds an old file; or on
Windows a file with an old time was made there or put in its place. The print is then settled and the
stale fact is kept. Where a read can name its paths only once it is over, as another program's read
does, call `Begin` with the paths it found, read again, and keep the second fact only if that read
found the same paths.

### A cache and a watch

A cache asks `Moved`, which says that a file changed just before the read has moved, so the fact is
read again. A watch asks `Changed`, which does not count that: it answers true once a path reads
otherwise than at `Take`, or at once where one was swapped during the read, since the fact may be the
old file's. What it gives up is a file written again inside one tick of its file system's clock with
its size kept, which it does not see until the file next changes. So no fact may be kept on its answer.

## What it holds

| call | what it does |
|---|---|
| `Begin(paths...)` | Notes the moment a read of a fact from `paths` begins and looks at each path. Call it just before the read. A relative path is held joined as text to the working folder, its links resolved, and is not cleaned: `link/..` is kept as the kernel reads it, so the print stands for the same file after a change of working folder. The path `""` names no file and is left out, so a print of it alone is a print of no path. |
| `Add(paths...)` | Looks at each path now, for a read that finds its paths as it goes. Call it before the path is opened, and with a folder before it is listed. `""` is left out. The read's start stays `Begin`'s. A path added again keeps its first look too, a copied `Look` holds nothing the other copy adds after, and the zero `Look` stays zero. It is not safe for several goroutines at once. |
| `Take()` | The print of the paths `Begin` and `Add` looked at, each looked at again. Call it just after the read: a path that reads otherwise than at its first look is not settled, nor one whose time is within `Settle` of the read's start, nor a print of no path. The zero `Look`'s is the zero `Print`. |
| `Settled()` | Whether the print holds a path, every path read the same at its first look and at `Take`, every path's time is older than `Settle` before the read's start, and every path's stat answered. Only a settled print says a fact still stands. |
| `Moved()` | The first path that no longer reads as the print found it, and true; or "" and false. A print not settled has moved at its first unsettled path, and a print of no path, the zero `Print` among them, has moved at "". |
| `Changed()` | For a watch: the first path that reads otherwise than at `Take`, or that read otherwise at `Take` than at its first look, and true; or "" and false. A time within `Settle` alone does not count, nor a stat that failed at both looks and still fails. The zero `Print` has changed at "", and so has one read back as moved; a print `Take` gave of no path never changes. |
| `Paths()` | The paths the print holds, in the order `Begin` and then `Add` were given them, a relative one joined to the working folder. `""` is never among them. |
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
