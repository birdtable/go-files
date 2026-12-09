# fileid

`fileid` gives an open file's identity as a value a program can keep and compare: two names that
reach one file give one `ID`, and a file made at a name another file left gives another. It reads
the identity from the open file, never from its name, so a file put at the name after the open
does not answer. On Unix the `ID` is the device and inode of the file's stat; on Windows it is the
volume's serial number and the file's 64-bit index. It imports the standard library alone, with
the refusal `write`, `confine` and `lock` share.

Built on `os.File`'s `Stat` and `syscall`'s `Stat_t` on Unix, and `syscall`'s
`GetFileInformationByHandle` on Windows. It adds the identity as one comparable value on both, and
the refusal of an index that tells a file from no other. The program configures nothing: it hands
`Of` an open file.

## Install

```sh
go get github.com/birdtable/go-files/fileid@latest
```

The full API is on [pkg.go.dev](https://pkg.go.dev/github.com/birdtable/go-files/fileid).

## How it works

`os.SameFile` compares two `FileInfo`s, but gives nothing to store, so a program that indexes
files, or watches a log to see it replaced, keeps an `ID` instead and compares it with the next
file's. A system reuses an identity once its file is gone from every name and every open handle,
so an `ID` kept past that names whatever file takes it next: compare it while the file it came from
is still there, or with the file's size and time besides.

## What it holds

| call | what it does |
|---|---|
| `Of(f)` | Answers `f`'s `ID`: one file opened by any of its names gives one `ID`, and two files there at once give two. A Windows file whose index tells it from no other, a zero one (every file on a WebDAV drive or some SMB servers) or an all-ones one (some files on ReFS, whose real ID is 128-bit), is refused with `ErrNoFileIndex`, which is `write.ErrNoFileIndex` and matches `errors.ErrUnsupported`, as every such file would read one `ID`. A nil `f` is `os.ErrInvalid`. Each refusal answers the zero `ID`. |

## Per system

| call | Linux | macOS | Windows | FreeBSD and the others |
|---|---|---|---|---|
| `Of` | the device and inode of `fstat` | the same | the volume serial number and file index of `GetFileInformationByHandle`, or `ErrNoFileIndex` for a zero or all-ones index | the device and inode on every Unix; plan9, js and wasip1 do not build `fileid` |
