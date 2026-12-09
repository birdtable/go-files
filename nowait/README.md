# nowait

`nowait` opens a file by a path a program is handed, as `os.OpenFile` does, and never waits for a
pipe's other end. That is all it adds, with `Read`, which reads a regular file by its path through
that open, capped. It follows a link at any component, the last included, as `os.OpenFile` does,
and holds the path beneath no folder. `Open` checks nothing of what it opened, so the caller checks
what it got; `Read` takes a regular file alone, by the handle's `Stat`. A program that must follow no
link opens and reads through [`confine`](../confine/README.md) instead. It imports the standard
library alone, and on Windows `internal/winapi`.

## Install

```sh
go get github.com/birdtable/go-files/nowait@latest
```

The full API is on [pkg.go.dev](https://pkg.go.dev/github.com/birdtable/go-files/nowait).

## How it works

Built on `os.OpenFile`, with `O_NONBLOCK` on Unix, and `O_NOCTTY` besides for `Read`; `Read` on
Windows opens by `internal/winapi`'s `OpenFolder`, a `CreateFile` that asks for identification
alone. The program configures the path, `Open`'s flags and mode, and `Read`'s cap.

## What it holds

| call | what it does |
|---|---|
| `Open(name, flag, perm)` | Opens `name`, a clean absolute path, as `os.OpenFile` does, and never waits: on Unix it is made with `O_NONBLOCK`, so a pipe at `name` opens at once to be read, or is refused at once (`ENXIO`) to be written with no reader; a regular file or a folder reads and writes as without. One call on every system. It follows a link at any component and checks nothing of what it opened. A name that is not absolute, or not clean as `filepath.Clean` gives it, is refused with an `*fs.PathError` matching `fs.ErrInvalid`, and nothing is opened. On Windows it asks for no quality of service, as `os.OpenFile` asks none, so a name that is a pipe, or a link or a junction to one, gives the pipe's server the caller's token at impersonation, to act as the caller: a caller handed a name another account chose judges it with [`trust`](../trust/README.md) first. |
| `Read(name, limit)` | Opens `name` as `Open` does, read-only, but on Windows by an open of its own that asks for identification alone (below), and answers the bytes of a regular file of at most `limit` bytes, read from that handle alone. On Unix it adds `O_NOCTTY`, so a terminal at `name` never becomes the caller's controlling terminal. It waits as long as the file's own read does: a regular file whose read waits, such as Linux's `trace_pipe` or one on a FUSE or a hard-mounted NFS volume, holds `Read` until the read answers. What opened as anything but a regular file by the handle's `Stat` (a pipe or a link to one, a folder, a device) is refused with `ErrNotRegular` and nothing is read. A file longer than `limit` is refused whole with `ErrOverCap`, told by reading `limit+1` bytes, so no more is ever read and a file is never cut; one of exactly `limit` bytes is answered. A `limit` below zero, and a name `Open` refuses, match `fs.ErrInvalid`. A socket at the name is refused by the open on Unix, with the system's own error. Each refusal is an `*fs.PathError` naming `name`. The cap is on what is read, not on what `Stat` says. |
| `ErrNotRegular`, `ErrOverCap` | `Read`'s two refusals, matched with `errors.Is`. They are this package's own. |

## Per system

| call | Linux | macOS | Windows | FreeBSD and the others |
|---|---|---|---|---|
| `Open` | `open` with `O_NONBLOCK` | the same | `CreateFile`, as `os.OpenFile` makes it: an open there never waits for a pipe's other end, and asks for no quality of service, so a pipe's server, at a pipe name or at the end of a link, may act as the caller | `open` with `O_NONBLOCK` on a Unix; on a system that is not Unix, `os.OpenFile` with no flag added |
| `Read` | `Open` with `O_NOCTTY`, then `fstat` on the handle and `read` through `limit+1` bytes; a socket is refused by `open` (`ENXIO`) | the same, with the socket refused by `open` (`EOPNOTSUPP`) | not `Open`'s open but `internal/winapi`'s `OpenFolder`, a `CreateFile` read-only, sharing read, write and delete, with `SECURITY_SQOS_PRESENT` and `SECURITY_IDENTIFICATION`, so a pipe's server it reaches, at the name or through a link or a junction on the way, may learn who the caller is and act as it in nothing; a link at the name to another host's share is followed, and the open connects to that host and authenticates the caller to it, so a program that does not own the folder judges the path with `trust` first; then `GetFileInformationByHandle` through `Stat` and `ReadFile`. `SECURITY_SQOS_PRESENT` is one bit with `FILE_FLAG_OPEN_NO_RECALL`, so the open asks the system to leave a file's data in remote storage | on a Unix, `Open` with `O_NOCTTY`, `fstat` and `read`, with a socket refused by `open` with the system's own error; on a system that is not Unix, `Open`, then `Stat` and the read |
