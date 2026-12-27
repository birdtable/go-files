# journal

`journal` changes several files beneath an `os.Root` as one. A run is begun, each file's old
bytes are kept and each step is journalled before it is made, and the run is either done, or
rolled back to every file's old bytes: by the caller, or after a crash by `Recover`. A run said
done can later be taken back whole with `Undo`, from the journal alone. It imports the standard
library, `write`, `confine`, `lock` and `trust`.

## Install

```sh
go get github.com/birdtable/go-files/journal@latest
```

The full API is on [pkg.go.dev](https://pkg.go.dev/github.com/birdtable/go-files/journal).

## How it works

Built on `write`'s temp-and-rename write, `confine`'s open, which follows no link, `lock` and
`trust`. It adds the journal, the copies tied to each write by their digests, and the one roll
back that `RollBack`, `Recover` and `Undo` all run, read from the journal and never from memory.
The program configures the journal's folder, the root, each run's id and extra, and each
`Replace`'s options.

A journal is one folder the caller names, which only its account may read or write. It holds the
journal file, `journal`; the lock, `lock`, and its holder note, `holder`; and the copies of the
old bytes, beneath `copies/<run>/`.

## What it holds

| call | what it does |
|---|---|
| `Open(dir, who)` | Opens the journal in the folder `dir`, an `*os.Root`, once `trust.Held` passes it as a `trust.PrivateFolder` for `who`. A folder another account may read or write is refused with trust's `*Unsafe`. |
| `j.Begin(id, root, extra)` | Begins run `id` on `root`, taking the journal's lock, not waiting, until `Done` or `RollBack`. `id` is 1 to 64 of `A-Z`, `a-z`, `0-9`, `_` and `-`. `extra` is the caller's own JSON, or nil, kept compacted and handed back by `Runs`, never read. |
| `c.Replace(name, data, opts...)` | Replaces `name` whole by `write.FileIn`, once its old bytes are kept and the step journalled. A name that was not there is made with `write.NoReplace`. |
| `c.Append(name, data)` | Adds `data` to the end of `name`, holding the file open from its read to its write. A name that was not there is made owner-only. |
| `c.Remove(name)` | Removes `name` by `write.RemoveIn`, while it holds the digest kept. |
| `c.Done()` | Ends the run done, which makes it all-new, and lets the lock go. |
| `c.RollBack()` | Rolls the run back, ends it rolled back, and lets the lock go. It cuts off a line a failed write left short, and rolls back a run whose end done reached the journal though `Done` failed, as `Undo` does; where that roll back fails before it journals a put-back, the run stands done, and its error says so. |
| `j.Recover(root)` | Rolls back the run left open in the journal, if there is one. The library starts no recovery of its own: a program calls `Recover` at its start, or when `Begin` answers `ErrOpen`. |
| `j.Runs()` | Every run in the journal, newest first, as `Run{ID, Outcome, Began, Extra, Kept}`, each kept file as `Kept{Name, Copy, Existed, Before, After}`. It takes no lock. |
| `j.Undo(id, root)` | Rolls back run `id`, ended done, as `RollBack` rolls back an open one. |
| `j.Forget(id)` | Removes a closed run's records and then its copies from the journal's folder, with every other folder beneath `copies/` that is named as a run and that no run in the journal names. |
| `Mode`, `Shared`, `KeepMode`, `KeepOwner` | `Replace`'s options, each `write`'s of that name. |
| `IfHolds(sum)` | `Replace` goes on only if the file, when it is read to be kept, holds what has this SHA-256. |
| `ErrOpen`, `ErrChanged`, `ErrJournal`, `ErrVersion`, `ErrDone` | What a refusal of an open run, of a file another hand changed, of a journal or copy not as this package writes it, and of a newer format match; and what a failed roll back of a run that stands done matches too. |

Each operation takes a clean, local, slash-separated UTF-8 name, as `confine.Local` gives it,
beneath the root. Two names of one run that a folder which folds case would take as one are
refused.

### A run, step by step

1. `Begin` takes the lock, removes a `copies/<run>/` that a stopped `Forget` left, writes the run's
   `begin` record and makes `copies/<run>/`.
2. The first time the run touches a file, its bytes are read, written to its copy with
   `write.NoReplace` and flushed, and then its `kept` record is journalled: the name, whether it
   existed, the SHA-256 of its bytes, its mode, and the copy's name.
3. Each operation journals its `step` record, the operation and the SHA-256 the file will hold
   after it, before it touches the file. It then writes over the file only while the file holds
   what the journal says it held, and reads it back against the `step`'s digest.
4. `Done` journals the `end` record, `done`. Only once that line is on disk is the run all-new.
5. A roll back first checks that every file of the run holds its old bytes or what one of the
   run's steps left, and touches nothing if one does not. Then, newest first, each file is put
   back from its copy, the copy checked against its kept digest first, with a `put-back` step
   journalled before it and the file read back after. Then it journals `end`, `rolled back`.

Every record is appended and flushed before the effect it announces, and the folder is flushed
when the journal file is made. A crash at any point leaves a run either ended or open; `Recover`
finishes an open one, and a `Recover` killed in turn is finished by the next.

`Forget` writes the journal again without the run's records first, and removes the run's copies
only then. A crash in between leaves copies that no run names, never a run without its copies: the
next `Forget`, of that run again or of any other, removes them. Beneath `copies/` a name that is
not of a run's form, or is not a folder, stays as it is.

### What is refused

| refusal | matching | what is left |
|---|---|---|
| A journal folder another account may read or write | trust's `*Unsafe` | nothing opened |
| A second `Begin`, `Recover`, `Undo` or `Forget` while a change holds the lock, in this process or another | `lock.Held`, naming the holder | nothing touched |
| `Begin` while a run is open in the journal | `ErrOpen` | nothing touched: `Recover` first |
| A run id outside the alphabet, or one the journal holds already in any case | `fs.ErrInvalid`, `fs.ErrExist` | nothing journalled |
| `extra` that is not JSON | `fs.ErrInvalid` | nothing journalled |
| A file another hand changed mid-run, or between its copy and its write | `ErrChanged` | the change failed, the file not written over |
| A step's name that leads through a link at any of its folders; any name with a folder, where the system cannot open a folder with no link followed | `confine.ErrOutside` | the change failed: nothing written where the link was there by the step's last look before its write; where it came after that look, the file written in the folder the step held, under that folder's new name |
| The same, of a file a roll back, `Recover` or `Undo` puts back | `confine.ErrOutside` | that file not put back, or, where the link came after the put-back's last look, written in the folder it held and not put back until its name leads to that folder again; the run open, or done where it was ended done and nothing was put back |
| A `Replace` with `IfHolds` of a file that holds other bytes | `ErrChanged` | the change failed, nothing of that file kept |
| `Shared` with `Mode`; a name not clean, local, slash-separated and UTF-8; two names one in a folder that folds case | `fs.ErrInvalid` | the change failed |
| `Remove` of a name that is not there | `fs.ErrNotExist` | the change failed, nothing kept |
| Any operation, or `Done`, after a failed one | the first failure | the change failed: only `RollBack` goes on |
| A roll back, `Recover` or `Undo` that finds a file holding what the run never wrote | `ErrChanged` | nothing touched, the run open, or done where it was ended done and nothing was put back |
| A copy whose bytes differ from its kept record | `ErrJournal` | nothing more put back, the run open, or done where it was ended done and nothing was put back |
| `RollBack` of a run whose end done reached the journal, or `Undo` of a run ended done, that fails before it journals a put-back | `ErrDone`, and the failure | the run done, all-new as the journal says: `Begin` goes on, `Recover` leaves it, `Undo` takes it back |
| A bad line in the journal, or a record that does not follow from the lines before | `ErrJournal` | nothing touched |
| `RollBack` of a run the journal does not hold | `ErrJournal` | nothing touched, the lock let go |
| A record of a newer format than this package reads | `ErrVersion` | nothing touched |
| `Undo` of a run rolled back already, or of one not there | `fs.ErrInvalid`, `fs.ErrNotExist` | nothing touched |
| `Undo` while a run is open, or `Forget` of the open run | `ErrOpen` | nothing touched |
| `Forget` of a run not there | `fs.ErrNotExist` | no run touched; the copies that no run in the journal names removed |
| `Forget` that cannot remove the copies, once the records are gone | the system's error, or `confine.ErrOutside` | the run forgotten, as the error says; the copies left, for the next `Forget` |

## The format

The journal is JSON Lines: one record a line, each ended by `\n`. Each record has `v`, the format,
`1`; `kind`; and `run`, the run's id. The fields are written in this order, each only where its
kind holds it, with the digests as lowercase hex SHA-256:

| kind | fields |
|---|---|
| `begin` | `time`, UTC, RFC 3339 with nanoseconds; `extra`, the caller's JSON, where given |
| `kept` | `name`; `existed`, where it did; `before`, its digest, where it existed; `mode`, its permission bits, where it existed; `copy`, `copies/<run>/<n>` for the run's nth file |
| `step` | `name`; `op`, one of `replace`, `append`, `remove` and `put-back`; `after`, the digest it leaves, absent where it leaves no file; `shared`, where `Shared` was asked |
| `end` | `outcome`, `done` or `rolled back` |

A line is read only if it is exactly the line this package would write for its record, field by
field and byte for byte. A record of a `v` above `1` is refused with `ErrVersion` before it is
read further. A last line with no `\n`, which a crash cut short, is ignored, and the next change
or `Recover` cuts it off. `Undo` appends to a run ended done: its `put-back` steps and a second
`end`, `rolled back`.

## What is promised

- After `Recover`, every file of a run is all-old, as it was before `Begin`, or all-new, as the run
  left it, and all-new only where the run's `end done` was on disk. A crash at every boundary of a
  four-file change, one file replaced, one appended to, one removed and one new, and at every
  boundary of its roll back, is tested by killing a child process there.
- No roll back writes over a file that holds what the run never wrote.
- No copy is put back whose bytes differ from its kept digest.
- Each file is put back with the permission bits it had on Unix, and on Windows with `write`'s
  private list, or as `Shared` where the run's last operation on it was `Shared`.
- `Runs`, `Undo` and `Forget` work from a closed run's record alone, in another process.
- Every run in the journal has all its copies, wherever a `Forget` stops, and after the next
  `Forget` no folder of copies is left that no run names. This too is tested by killing a child
  process at each point.

## What is not promised

- A file's owner is not put back: a file put back is this account's, as `write` makes it.
  `KeepOwner` holds for the run's own write alone.
- `Append` writes in place. A power loss in the middle of its write may leave a file whose end
  is torn; `Recover` then refuses it with `ErrChanged`, and the copy is still in the journal's
  folder for the caller to put back by hand.
- A file is held whole in memory, and its copy written whole: the journal is for files a program
  writes whole, not for large ones.
- The journal does not name the root a run was begun on. The caller hands `Recover` and `Undo`
  the same root it handed `Begin`.
- One journal serves one root at a time. Two journals over one root are two programs' business.
- `Forget` removes a closed run whole. Nothing trims a journal on its own.

## The same on every system

The format, the records and the refusals are the same on Linux, macOS and Windows. On Windows a
file has an access list, not a mode: `Mode` and `KeepMode` are refused there where `write`
refuses them, with `write.ErrNoMode`, and a file put back has `write`'s private list, or
`Shared`'s.
`write`'s refusals of each system hold for every file the journal writes, its copies among them.

## Why not another library

A program that changes several files as one usually writes each by temp-and-rename and hopes no
crash falls between them. A database or a version control tool keeps a journal of its own, for
its own files. `journal` keeps one for a program's own files, beneath an `os.Root`, with the
copies tied to each write by its digest, and refuses rather than writes over what another hand
changed.
