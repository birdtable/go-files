# filestest

Helpers for a program's tests that write a file, write a program the test then starts, take a
folder a trust walk accepts, copy a fixture tree, read a folder's files into a map, hold a log as an Append in progress does, leave a tree read-only as a module cache is, make a named pipe and read one to its end, naming no mode and no temp path, and check a program's
names against every system's rules and the one list of hostile names, on every
system. Each calls `t.Helper()` and fails the test, saying the path, when the call under it fails. Each but
`Files`, `ReadOnly`, `Pipe`, `PipeIn` and `PipeReader` is the library's own call under it, and none of those skips. `Files` and `ReadOnly` go through `os.Root` and skip no test, and `Files` reads each file by `confine.ReadCapped`. The other three make a pipe by `mkfifo` or `mkfifoat`, so a test names no syscall and needs no build tag, and skip the test on Windows, saying why. No package of go-files imports it outside its tests.

## Install

```sh
go get github.com/birdtable/go-files/filestest@latest
```

The full API is on [pkg.go.dev](https://pkg.go.dev/github.com/birdtable/go-files/filestest).

## How it works

Built on the standard library's `testing.T` and on this module's own calls, `write`, `confine`, `trust` and `appdirs`, and on `golang.org/x/sys` for the pipes. It adds the test's side of them: each helper picks the mode and the temp folder so the test names neither, fails the test saying the path where the call under it fails, and lets go of what it holds when the test ends, `Private`'s folder, `HoldLog`'s hold, the modes `ReadOnly` took and `PipeReader`'s end. The program configures the paths, the content, `CopyTree`'s two folders, `Files`' folder and the names it skips, `HoldLog`'s root and name, `ReadOnly`'s paths, and the pipe's path, or root and name, and mode. The modes and the place of `Private`'s folder are fixed, as below.

## What it holds

| call | what it does |
|---|---|
| `WriteFile(t, path, content)` | `write.File(path, content)`: the library's private file, 0600 on Unix and the owner-only list on Windows. It makes no missing folder. |
| `WriteProgram(t, path, content)` | `write.File(path, content, write.Runnable())`: 0700 on Unix and the owner-only list on Windows, with the fork lock held from the create to the close, so the test starts it at once, with no "text file busy". It makes no missing folder. |
| `CopyTree(t, dst, src)` | `confine.CopyTree` from the root at `src` to the root at `dst`, a folder that is there, each path made absolute from the working folder first: each folder 0700 and each file 0600, or 0700 where the source is runnable, on Unix, the owner-only list on Windows, and each link that leads inside `src` made again to the same name in `dst`. It flushes nothing, where `confine.CopyTree` flushes the folder above each folder it makes: the same walk, refusals and modes, and a power cut may lose the copy, as it loses the test that made it. |
| `Files(t, dir, skip...)` | Every file below `dir`, by its slash path from `dir`, with its bytes, as a `map[string]string`, so a test compares a folder before and after with `maps.Equal`. `skip` names folders, each by its own name and not a path, that are not entered at any depth below `dir`: `Files(t, dir, ".git")`. `dir` itself is always entered, and may be reached through a link; a file of a skipped name is read. Folders are not in the map, so an empty one is not seen. |
| `HoldLog(t, root, name)` | Holds the log at `name` beneath `root` as a `write.Append` in progress holds it, by Append's own open, refusals and hold, until the `release` it answers is called or the test ends: an Append from this process or another waits until its ctx ends and is then refused with ctx's error. A log that is not there is made empty first, as `write.File` makes a file, by the root's name (`root.Name()` joined to `name`), not through its handle, so a root whose folder was moved makes it where that name now leads. `release` may be called more than once. |
| `Private(t)` | A new folder of this account's alone, which `trust.Path` judges a `trust.PrivateFolder` where on Unix it refuses `t.TempDir`'s (0777 less the umask). It is one folder `confine.MkdirFresh` makes in the account's own temp folder for the app `filestest`: `appdirs.TempOverflow`'s in a Linux user namespace that maps this account and not root, and `appdirs.Temp`'s where that is refused with `trust.ErrOverflow`. Its path holds no link and no test's name, and two calls, from parallel tests or two test binaries, never answer one folder. At the test's end it is removed with all it holds; a removal that fails fails the test. On Windows `t.TempDir`'s folder may pass the walk or not, as `TEMP` names a folder of the account's alone or one others share, so a test calls `Private` on every system. |
| `ReadOnly(t, paths...)` | Leaves each path, a file, or a folder with every folder and plain file beneath it, as the go command leaves a module cache: on Unix without its write bits, so nothing in such a folder can be removed or made, and on Windows with the read-only attribute. For a test of a program that must remove or replace such a tree, as `confine.RemoveAllOwned` does. A link, a pipe or anything else beneath a folder is left as it is, and no link is followed. At the test's end each name still there, and still of its kind, gets back the mode it had, and a file or a link that took a folder's place is left, with all beneath it, so `t.TempDir`'s folder can go, when the test asked for that folder first. It refuses no write for sure: root writes past the bits, and on Windows a file is made in a folder with the attribute as in any other. For a write that must fail, `trusttest.DenyWrite`. |
| `AllPortable(t, paths...)` | Each slash-separated path through `confine.Local`, and each of its names through `confine.Portable`, a name's refusal said before `Local`'s, so the answer is the same on every system; and every two paths whose leading names, spelled apart, have equal keys, which a folder that folds case or a normal form reads as one: `a/README` and `a/readme` as files, and `A/x` and `a/y` as the folders `A` and `a`. It fails the test once, naming each path refused with its rule and each pair that meets, a line each in sorted order, and says nothing when all pass. |
| `HostileNames()` | A fresh copy of the one list of names and paths a program must refuse, each with the rule that refuses it in the library's words (`HostileName{Path, Why}`): drive letters, backslashes, rooted and climbing paths, the device names Windows keeps, a trailing dot and space, 8.3 short names, `.git` in any case and disguise, the format and default-ignorable code points, the HFS+ ignorable ones among them, the characters that fold to several, and a file's fork on macOS; most rows are go-git's own tests of `.git` (Apache-2.0, in `NOTICE`). `confine`'s own tests read it: each is refused saying its `Why`, and every reason `Portable` and `Local` give is said by some entry's refusal. |
| `Pipe(t, path, perm)` | A named pipe, a FIFO, at `path`, made by `mkfifo` with the permission bits of `perm` less the umask, for a test of a read that must never wait; nothing writes it, so a read-only open with `O_NONBLOCK` opens at once and reads to its end. It makes no missing folder. On Windows, which keeps its pipes on a device of their own and not in a folder, it skips the test, saying so. |
| `PipeIn(t, root, name, perm)` | `Pipe` at `name` beneath `root`: the name must be local, and its folder is opened through `root`, by `os.Root`'s rule for links, so a link that stays inside the root is followed and one that leads outside it fails the test; the pipe is made at that folder's handle by `mkfifoat`. The name is checked before the skip on Windows, so a name that leaves the root fails the test there too. |
| `PipeReader(t, path, perm)` | `Pipe` at `path`, and its read end, an `io.Reader`, already open, so a writer never waits for a reader. A read waits for the first writer, then for its bytes, and answers `io.EOF` once every writer has closed the pipe and its bytes are read, and from then on; a writer that wrote and closed before the first read is not missed. A read with no byte and no end fails the test once nine tenths of the time left to the test's deadline, when it began, have gone, or after a minute in a test with no deadline, and says whether no writer came or one still holds the pipe. It may be read from any goroutine, and is closed at the test's end. It waits by `select`, as macOS tells neither `poll` nor Go's poller that the last writer has closed a pipe. |

## Refusals

| refusal | how the test fails |
|---|---|
| `WriteFile` or `WriteProgram` to a path whose folder is missing, or any error of `write.File` | `Fatalf`, saying the path; no folder is made |
| `Private` with no account's own temp folder (`appdirs.Temp` refused) or no fresh folder in it (`confine.MkdirFresh` refused) | `Fatalf`, saying why |
| `Private`'s folder that cannot be removed at the test's end | `Errorf`, saying the path |
| `CopyTree` with any error of `confine.CopyTree`, a link that leads outside `src` or a name already in `dst` among them | `Fatalf`, saying both paths; what it made stays in `dst` |
| `Files` of a folder with no file below it, or none but in skipped folders | `Fatalf`, saying `dir` and the names skipped, so no compare passes on nothing |
| `Files` at a link, a junction, a pipe, a socket or a device below `dir` | `Fatalf`, saying `dir` and the name, which is not opened |
| `Files` at a file or a folder below `dir` that cannot be read, or a `dir` that is missing | `Fatalf`, saying `dir`, and the name below it |
| `HoldLog` beneath a root on a host's pipes, refused as `write.Append` refuses it before any open beneath it | `Fatalf`, saying the name and `root`; the pipe sees no client |
| `HoldLog` on a link, a folder or anything else that is not a plain file, a log with a second name, a Windows volume with no file index, or a log another writer moves at each of 8 tries | `Fatalf`, saying the name and `root`; what is at the name is left as it was |
| `HoldLog`'s let-go that fails, at `release` or the test's end | `Errorf`, saying the name and `root` |
| `ReadOnly` with a path that is missing, or is itself a link or neither a folder nor a plain file, or a mode the system does not let it change | `Fatalf`, saying the path; what it changed before is put back at the test's end |
| `ReadOnly`'s mode that cannot be put back at the test's end | `Errorf`, saying the path |
| `AllPortable` with a path refused, or two paths that meet where a folder folds case or a normal form | `Errorf`, once, naming each such path with its rule and each such pair |
| `Pipe`, `PipeIn` or `PipeReader` with a name already there, a link among them, or a missing folder | `Fatalf`, saying the path, or the name and `root`; what is at the name is left as it was |
| `PipeIn` with a name that is not local (absolute, or climbing out by `..`), or whose folder leads outside the root through a link | `Fatalf`, saying the name and `root`, before the skip on Windows; nothing is made |
| `PipeIn` on macOS, FreeBSD and the others, where the pipe made by the path of its folder is not at the name in the folder opened through `root`, as a folder on the way changed | `Fatalf`, saying the path; the pipe stays where it was made |
| `PipeIn` on macOS, FreeBSD and the others, in a root opened by a path that is not absolute, which a change of the working folder would send elsewhere | `Fatalf`, saying the folder's path; nothing is made |
| `PipeReader` with a `perm` that lets this account read nothing, or in a process that holds more files than `select` takes | `Fatalf`, saying the path; the pipe stays |
| a read of `PipeReader`'s past its bound: no writer came, or one still holds the pipe | `Errorf`, once, saying the path and which of the two; that read and every one after answer an error matching `os.ErrDeadlineExceeded` |
| a read of `PipeReader`'s after the test's end, or one that waits then | no failure: it answers `os.ErrClosed` |

## Per system

| call | Linux | macOS | Windows | FreeBSD and the others |
|---|---|---|---|---|
| `WriteFile` | 0600 | the same | the owner-only list | 0600 |
| `WriteProgram` | 0700, under the fork lock | the same | the owner-only list | 0700, under the fork lock |
| `CopyTree` | folders 0700, files 0600 or 0700 by the exec bit, links made again | the same | folders the owner-only list, files their folder's, a link to a folder a junction | FreeBSD: as on Linux. NetBSD and the others: a tree with a link fails the test |
| `Files` | the same answer on every system, with slash paths | the same | the same; a junction is refused as a link is | the same |
| `HoldLog` | `flock` on the whole log, as Append | the same | `LockFileEx` on the one byte far past the log's end that Append locks, which `lock.Take` does not | as on Linux |
| `Private` | `<temp>/filestest-<uid>/t` and 16 hex digits, 0700; `TempOverflow`'s in a user namespace that maps this account and not root | `Temp`'s, 0700 | `<temp>\filestest\t` and 16 hex digits, the owner-only list | `Temp`'s, 0700 |
| `ReadOnly` | the write bits taken from files and folders; root removes past them | the same | the read-only attribute on files and folders | as on Linux |
| `AllPortable`, `HostileNames` | the same answer on every system: the strictest of their rules, held on every host | the same | the same | the same |
| `Pipe` | `mkfifo` | the same | skips the test, saying Windows keeps no named pipe in a folder | `mkfifo` |
| `PipeIn` | `mkfifoat` at the handle of the name's folder, opened through the root | `mkfifo` by the path of the folder opened through the root, which `golang.org/x/sys` gives no `mkfifoat` for, then the pipe looked at from the folder's handle with no link followed and held to be the one at the path | checks the name, then skips the test as `Pipe` does | NetBSD and OpenBSD: as on Linux. FreeBSD: as on macOS |
| `PipeReader` | `Pipe`, then a read end opened with no wait, which waits by `select` | the same | skips the test as `Pipe` does | the same, and not run by our tests |
