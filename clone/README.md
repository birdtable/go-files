# clone

`clone` makes a copy-on-write clone of a folder tree: the clone shares the source's data blocks,
so no file's data is copied to make it, and each side's later writes are its own.
Where the file system cannot clone, it says so with `ErrNoClone`, and the program copies its own
way: `clone` never copies in full.

## Install

```sh
go get github.com/birdtable/go-files/clone@latest
```

The full API is on [pkg.go.dev](https://pkg.go.dev/github.com/birdtable/go-files/clone).

## How it works

On macOS, one `clonefile(2)` call clones the whole tree, with `CLONE_NOFOLLOW` and
`CLONE_NOOWNERCOPY`. On Linux, a walk through `os.Root` at both ends, which follows no link, makes
each folder and link again and clones each regular file with the `FICLONE` ioctl, which XFS with
reflink, btrfs and bcachefs take. A file system that cannot clone, or two file systems, give the
system's `EXDEV`, `ENOTSUP` or `EOPNOTSUPP`, which `Tree` answers wrapped with `ErrNoClone`, and
the folder it made is removed. No other error is taken for "cannot clone".

## What it holds

| call | what it does |
|---|---|
| `Tree(ctx, src, dst)` | Clones the folder `src` to `dst`, which must not exist, in a parent that must. `src` must be a folder itself, not a link to one or a file. A `dst` inside `src`, a `src` inside `dst`, or the two as one folder, once each path's links are followed, is refused with an error naming both, before anything is made. A `dst` that exists answers an error matching `fs.ErrExist`, and is left as it is, a `src` inside it among them. A file system that cannot clone answers `ErrNoClone`, with its cause, `EXDEV`, `ENOTSUP`, `EOPNOTSUPP` or `errors.ErrUnsupported`, reached by `errors.Is` too. On any failure, `ctx`'s among them, `Tree` removes what it made and nothing else. |
| `ErrNoClone` | The clone the file system cannot make: copy instead. |

What a clone keeps, on both systems: each entry's bytes, its permission bits, the sticky bit, a
file's access and modification times, and a link's target, even one outside `src`. Setuid and
setgid bits are off, a folder's as well as a file's; each folder's times are the clone's own; the
caller owns every entry; no ACL of `src`'s is copied; and two names of one file come out as two
clones.

## Per system

| call | Linux | macOS | Windows | FreeBSD and the others |
|---|---|---|---|---|
| `Tree` | a walk, `FICLONE` per file; `dst` is made and opened in a root held on its parent and held to be the folder made, and a link swapped in for it is refused with nothing cloned into or removed through it, as is the empty `dst` on a mount that reports another owner for it, NFS with root squashed among them, which is left; each folder of `src` is walked through a root of its own, held to be the folder looked at, its mode read through it, and one swapped since its look is refused, as is `dst` met as a folder of `src`; a FIFO, device or socket in `src` is an error naming it; no extended attribute is copied; `ctx` is checked before each entry | one `clonefile(2)`, and nothing removed after one that fails; extended attributes are kept; a FIFO or a socket in `src` is cloned as one; `dst` takes the ACLs its parent passes down; `ctx` is checked once, before it | `ErrNoClone`, wrapping `errors.ErrUnsupported`, once `ctx` is checked, with no look at either path, and no `dst` | as Windows |

## What it imports

The standard library and `golang.org/x/sys/unix`.
