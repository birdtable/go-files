# keep

`keep` holds bytes by key on disk, across processes, each entry held by the `fileprint` print of
the files its bytes were read from. A program that asks a tool the same question on every run can
answer from disk while none of those files moved, and asks afresh once one did. Any doubt is a
miss, never an error to the caller: the worst a store can do is make the program ask again.

It keeps nothing on Windows.

## Install

```sh
go get github.com/birdtable/go-files/keep@latest
```

The full API is on [pkg.go.dev](https://pkg.go.dev/github.com/birdtable/go-files/keep).

## How it works

Each entry is a file of its own in a folder the caller names, held open as an `os.Root` from
`Open` to `Close`, so a folder renamed away or swapped afterwards is not followed. Its name is a
SHA-256 of the key, and it holds the whole key, the print as `fileprint`'s `MarshalBinary` wrote
it, the value, their lengths, and a SHA-256 of all of them. `Put` writes it with `write.FileIn`:
a temp file beside it, renamed over, so a reader sees the old entry or the new one and never half
of one. Two writers of one key each write a true answer and the last rename wins; no lock is
taken, so no reader waits.

`Get` trusts an entry only where no other account could have written it, checked on every read:
the folder is a real folder, no link, of this account and open to no group or other, and the entry
is a regular file of mode 0600 exactly, of this account, with one name, no larger than `MaxEntry`,
read through a handle held to be the file looked at. Then the entry must parse whole, with its sum,
hold the key asked for, and carry a print that decodes and has not moved. Anything else is a miss.

A print that is not settled is never kept, so a fact read while a file it came from changed is
asked again next time. The folder holds at most `MaxEntries` entries: a `Put` that finds more
removes the oldest by modification time, and removes the temp files a killed writer left more than
an hour ago.

## What it holds

| call | what it does |
|---|---|
| `Open(folder)` | The store in `folder`, an absolute, clean path, else `fs.ErrInvalid`. It makes the folder, and any folder above it that is missing, with mode 0700, and refuses with `ErrNotTrusted` a folder that is a link, is not a folder, is another account's, or has a group or other bit. |
| `Get(key)` | The value kept at `key`, and true, while its entry passes every check above and its print has not moved; otherwise nil and false. |
| `Put(key, val, print)` | Keeps `val` at `key`, held by `print`. A print that is not settled keeps nothing and is no error. An entry past `MaxEntry` is `ErrTooLarge` and is not written; a folder no longer this account's alone is `ErrNotTrusted`. |
| `Close()` | Lets go of the folder. Every `Get` after it is a miss, and every `Put` an error. |
| `MaxEntry`, `MaxEntries` | The most bytes one entry's file holds, 1 MiB, and the most entries the folder holds, 1,024. |

A `Store` is safe for several goroutines, and several processes may share one folder.

## Per system

| what it does | Linux | macOS | Windows | FreeBSD and the others |
|---|---|---|---|---|
| `Open` | makes and checks the folder | the same | makes nothing, no error | as Linux |
| `Get` | the checks above | the same | always a miss | as Linux |
| `Put` | writes the entry | the same | keeps nothing, no error | as Linux |

On Windows a stat gives no change time and no file identity, so a file written in place with its
size kept and its time set back would leave a print standing; `fileprint` writes no print there
that reads back as standing, and `keep` keeps nothing.

## What it imports

The standard library, and go-files' `fileprint` and `write`.
