# update

`update` reads a small JSON file, hands it to the program's change, and writes it back, all under
one lock, so two runs of a program that change one file at once each see what the other wrote, and
neither change is lost. A missing file is the type's zero value; a file that is there and is not
one JSON value the type holds is refused by its path, never read as empty and written over.

## Install

```sh
go get github.com/birdtable/go-files/update@latest
```

The full API is on [pkg.go.dev](https://pkg.go.dev/github.com/birdtable/go-files/update).

## How it works

Built on [`lock`](../lock/README.md)'s `Wait`, [`nowait`](../nowait/README.md)'s `Read` and
[`write`](../write/README.md)'s `File`, which keep runs apart, read a file without waiting on a
pipe, and replace a file whole. It adds the one call that holds the lock over the read, the change
and the write. The program configures the path, the change, how long the call waits for the lock,
by its context, and the write's options. The lock file's name, `<path>.lock`, the note's,
`<path>.holder`, and the JSON's indent of two spaces are fixed.

## What it holds

| call | what it does |
|---|---|
| `JSON(ctx, path, change, opts...)` | Takes the lock at `<path>.lock` by `lock.Wait`, reads the file into a `T`, hands it to `change`, and, only when `change` answers true and no error, writes it back as `json.MarshalIndent` with two spaces and a newline through `write.File` with `opts`. It answers whether it wrote. A missing file is `T`'s zero value, and the one file that is. A file that is empty, cut short, not JSON, `null`, a value `T` cannot hold, or with more than white space after its value is refused with `ErrTorn` and its path, and `change` is not called. A pipe at the path is refused at once with `nowait.ErrNotRegular`. A link at the path is followed by the read, a dangling one reading as a missing file, and the write replaces the link itself with a regular file, as `write.File` does. A field `T` does not hold is read without an error and dropped at the next write, so a program that must keep a newer program's fields keeps them in `T`. An error from `change` is answered as it is, and a panic in it lets the lock go and goes on up; neither writes anything. When `ctx` ends while another holds the lock, it fails as `lock.Wait` does, with `lock.Held` and `ctx`'s error. It writes no note, but taking and letting go of the lock remove a file at `<path>.holder`, as `lock` removes whatever is at its note path, a link there as the link. The lock file stays after the lock is let go, as `lock` leaves it. |

## Per system

| call | Linux | macOS | Windows | FreeBSD and the others |
|---|---|---|---|---|
| `JSON` | what `lock` and `write` do and refuse | as on Linux | as on Linux | as on Linux, where `lock` builds |

## What it imports

The standard library, `lock`, `nowait` and `write`.
