<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/mark/go-files-banner-dark.svg">
    <source media="(prefers-color-scheme: light)" srcset="docs/mark/go-files-banner-light.svg">
    <img src="docs/mark/go-files-banner-light.svg" width="285" alt="go-files">
  </picture>
</p>

# go-files

Write, lock and open files safely when another account on the machine may be working against you.

[![Latest Release](https://img.shields.io/github/v/release/birdtable/go-files)](https://github.com/birdtable/go-files/releases)
[![Go Reference](https://pkg.go.dev/badge/github.com/birdtable/go-files.svg)](https://pkg.go.dev/github.com/birdtable/go-files)
[![License](https://img.shields.io/badge/license-Apache--2.0-blue)](LICENSE)

## Features

- `trust` tells you whether anyone but you or root can change a file, or any folder above it, before you run or read it. It reads owners and access lists on Linux, macOS and Windows.
- `confine` opens names from untrusted input inside one folder and follows no link on the way, not even one that stays inside.
- `journal` changes several files as one. After a crash, `Recover` leaves them all as they were or all as you made them.
- `write` replaces a file whole, on Windows too: a reader sees the old file or the new one, and a power cut leaves one of the two.
- `lock` keeps two runs of your program apart, and tells the second run who holds the lock.
- `scratch` gives each run a folder of its own and clears the ones killed runs left, never one still in use.
- `treesum` pins a folder tree by one digest, links included, so you can check it before you run from it.

## Install

```sh
go get github.com/birdtable/go-files@latest
```

You need Go 1.27.4 or later. Import only the packages you use, such as `github.com/birdtable/go-files/write`.

## Quick start

Save a settings file whole. A reader never sees half of it:

```go
func ExampleFile() {
	dir, err := os.MkdirTemp("", "myprogram")
	if err != nil {
		log.Fatal(err)
	}
	defer os.RemoveAll(dir)
	settings := filepath.Join(dir, "settings.json")

	err = write.File(settings, []byte("{\"theme\": \"dark\"}\n"))
	if err != nil {
		log.Fatal(err)
	}
	b, err := os.ReadFile(settings)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Print(string(b))
	// Output: {"theme": "dark"}
}
```

Keep a second run out while the first is working. The second learns who holds the lock:

```go
func ExampleTake() {
	dir, err := os.MkdirTemp("", "myprogram")
	if err != nil {
		log.Fatal(err)
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, "myprogram.lock")
	note := filepath.Join(dir, "myprogram.holder") // the program names its note: lock names none

	l, err := lock.Take(path, note)
	if err != nil {
		log.Fatal(err)
	}
	defer l.Release()
	if err := l.Note("building"); err != nil {
		log.Fatal(err)
	}

	_, err = lock.Take(path, note) // a second run, while the first holds the lock
	var h lock.Held
	fmt.Println(errors.As(err, &h) && h.By == os.Getpid())
	// Output: true
}
```

Open a name a user gave you inside your folder. A link there is rejected, even one that leads back inside:

```go
func ExampleOpen() {
	dir, err := os.MkdirTemp("", "myprogram")
	if err != nil {
		log.Fatal(err)
	}
	defer os.RemoveAll(dir)
	root, err := os.OpenRoot(dir)
	if err == nil {
		err = confine.LinkFolder(root, dir, "uploads")
	}
	if err != nil {
		log.Fatal(err)
	}
	defer root.Close()
	f, err := confine.Open(root, "notes.txt", os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		log.Fatal(err)
	}
	f.Close()
	// uploads leads back to dir itself, and Open still rejects the name.
	_, err = confine.Open(root, "uploads/notes.txt", os.O_RDWR|os.O_CREATE, 0o600)
	fmt.Println(errors.Is(err, confine.ErrOutside))
	// Output: true
}
```

`go test` runs each of these and checks what it prints. Keep your files in a folder of your own, as these do, not in a shared one such as `/tmp`, where another account could make the file first. [`appdirs`](https://pkg.go.dev/github.com/birdtable/go-files/appdirs) names the folders to use.

## Packages

| Package | What it does |
|---|---|
| [`write`](https://pkg.go.dev/github.com/birdtable/go-files/write) | Replaces a file whole, power cut included. Also keeps a log under a size cap, keeps a copy and puts it back, puts a file already written in another's place, and swaps in a new copy of a running program. |
| [`lock`](https://pkg.go.dev/github.com/birdtable/go-files/lock) | Keeps two runs of a program apart. The kernel drops the lock when the holder exits, and the second run learns who holds it. It's between processes: for goroutines, use `sync.Mutex`. |
| [`jsonl`](https://pkg.go.dev/github.com/birdtable/go-files/jsonl) | Reads and writes JSON lines, one object a line, in a canonical form whose bytes round-trip, refusing a duplicate name or a bad line by its line number. |
| [`canon`](https://pkg.go.dev/github.com/birdtable/go-files/canon) | Writes a JSON value in RFC 8785's canonical form, the same bytes on every run, to sign, hash or compare, and reads JSON refusing what two readers could read two ways. |
| [`fileprint`](https://pkg.go.dev/github.com/birdtable/go-files/fileprint) | Keeps a fact read from files with their stats, and reads it again only once one of them changed, at one stat a path. A freshness check, not a trust check. |
| [`keep`](https://pkg.go.dev/github.com/birdtable/go-files/keep) | Keeps bytes by key on disk across processes, each entry held by the `fileprint` print of the files it was read from, in a folder of this account's alone, no access list on it or its entries. Any doubt is a miss, never an error. On Linux and macOS alone; off elsewhere. |
| [`confine`](https://pkg.go.dev/github.com/birdtable/go-files/confine) | Keeps a path beneath one folder, with no link followed. Also renames that never replace, a move of a link itself, tree copies, a second name for a file, folders made for one group, and an open that follows only links that stay inside the folder and never waits on a pipe. It isn't a sandbox: it holds paths, not your process. |
| [`portable`](https://pkg.go.dev/github.com/birdtable/go-files/portable) | Says whether a file name means one file, and the same one, on every system, and gives the key two names share where a folder folds case. A pure function over a string: it opens no file. |
| [`clone`](https://pkg.go.dev/github.com/birdtable/go-files/clone) | Clones a folder tree copy-on-write, sharing its data blocks: one `clonefile` on macOS, `FICLONE` per file on Linux. Where the file system cannot clone it answers `ErrNoClone`, and never copies in full. |
| [`trust`](https://pkg.go.dev/github.com/birdtable/go-files/trust) | Says whether you may believe a path, given who owns and can write it and each folder above it. `RootOwners` lists the owners it counts as root on this system. It's about owners, not signatures. |
| [`trust/trusttest`](https://pkg.go.dev/github.com/birdtable/go-files/trust/trusttest) | For tests: changes who may read or write a path, and puts it back when the test ends. |
| [`treesum`](https://pkg.go.dev/github.com/birdtable/go-files/treesum) | Pins a folder tree by one SHA-256 digest, each link taken as its text, and checks a tree against it. |
| [`journal`](https://pkg.go.dev/github.com/birdtable/go-files/journal) | Changes several files as one: all done, or all rolled back, by you or by `Recover` after a crash. It's a transaction, not a log. |
| [`scratch`](https://pkg.go.dev/github.com/birdtable/go-files/scratch) | Gives a run a folder of its own, held by a lock while the run lives, and sweeps away the folders of runs that ended without removing them. It never touches a folder that has no lock file. |
| [`fileid`](https://pkg.go.dev/github.com/birdtable/go-files/fileid) | Gives an open file's identity (device and inode, or volume and file index) as a value you can keep and compare. |
| [`inuse`](https://pkg.go.dev/github.com/birdtable/go-files/inuse) | Says which programs Windows lists as using a file, for the message when a remove or a replace fails. A hint, not proof, and on Windows alone; elsewhere it answers `ErrCannotAsk`. |
| [`nowait`](https://pkg.go.dev/github.com/birdtable/go-files/nowait) | Opens a file as `os.OpenFile` does, but never hangs on a pipe with nobody at the other end. Nothing here is asynchronous. |
| [`splice`](https://pkg.go.dev/github.com/birdtable/go-files/splice) | Replaces the text between two marker lines, or fills a base's named slots with a project's overrides, as a pure function over bytes. It has nothing to do with Linux's `splice(2)`. |
| [`jsonmerge`](https://pkg.go.dev/github.com/birdtable/go-files/jsonmerge) | Merges a project's JSON into a preset's, the project winning, the preset's key order kept and named lists merged by a key, refusing a duplicate name or a clash by its JSON pointer. |
| [`appdirs`](https://pkg.go.dev/github.com/birdtable/go-files/appdirs) | Names your program's config, state, cache, run and data folders on each system, makes a private temp folder, and says how much room a folder has. |
| [`filestest`](https://pkg.go.dev/github.com/birdtable/go-files/filestest) | For tests: writes a file or a program, copies a fixture tree, reads a folder's files into a map, holds a log open, leaves a tree read-only, makes a named pipe and reads one to its end, and checks names against every system's rules. |

[`ordered`](ordered/README.md) is a module of its own in this repository, with its own tags (`ordered/v0.1.0`) and changelog: YAML documents as values that keep key order and source lines, read strictly and written as JSON or YAML. It needs a YAML parser, which go-files does not, so it is added by itself: `go get github.com/birdtable/go-files/ordered`.

Each package stands alone, and its folder's README says what its calls promise on each system. go-files is built on [`golang.org/x/sys`](https://pkg.go.dev/golang.org/x/sys) for the system calls and [`golang.org/x/text`](https://pkg.go.dev/golang.org/x/text) for `portable`'s checks of a name. [`go-testkit`](https://github.com/birdtable/go-testkit) is for its own tests only, and no public package imports it.

## Platforms

| System | Architecture | What CI proves |
|---|---|---|
| Linux | amd64 | tested, on `ubuntu-latest` |
| Linux | arm64 | tested, on `ubuntu-24.04-arm` |
| Windows | amd64 | tested, on `windows-latest` |
| macOS | arm64 | tested, on `macos-latest` |
| Windows | arm64 | tested, on `windows-11-arm` |
| macOS | amd64 | built and vetted, not tested |
| Linux | 386, arm | vetted, not tested |
| WebAssembly (`wasip1`) | wasm | `portable`, `splice` and `jsonmerge`: built, not tested |

- **Linux** needs 5.8 or later for `trust` to read a mount's type. Below it, `trust` turns down every name on tmpfs, overlayfs, FUSE, NFS, 9p, btrfs and ZFS.
- **Windows** has access lists, not modes. By default, a file or folder you make gets a list that only your account and SYSTEM reach. On FAT and exFAT, which keep no lists, you get `ErrNoAccessList`.
- **`inuse`** answers on Windows alone. On every other system `inuse.By` gives `ErrCannotAsk`, never an empty answer.
- **WebAssembly**: CI builds those three packages with `GOOS=wasip1 GOARCH=wasm`, and runs none of their tests there. Nothing is promised there of any other package, and what `appdirs`' README says of `wasip1` isn't proved by CI.
- **Other Unix systems** aren't built or tested. `trust` turns down every name there, and `lock` doesn't build on AIX or Solaris.

## Compared with

- **`os.Root`**: if a relative link that stays inside the folder is fine, use it. `confine` is built on it, and adds no link followed at all, renames that never replace, and tree copies.
- [**`google/renameio`**](https://github.com/google/renameio): the same temp-file-and-rename write on Unix. It exports nothing on Windows, so pick it when you don't need Windows.
- [**`gofrs/flock`**](https://github.com/gofrs/flock): the same kernel lock, plus shared read locks. Pick it when several readers may hold a lock at once.

## Status

go-files is v0, so the API may still change between minor versions. Every change is listed in the [CHANGELOG](CHANGELOG.md) and on the [releases page](https://github.com/birdtable/go-files/releases).

## Docs

- [API reference](https://pkg.go.dev/github.com/birdtable/go-files)
- [Contributing](CONTRIBUTING.md)
- [Reporting a security problem](SECURITY.md): please don't open a public issue.

## License

[Apache-2.0](LICENSE). See also [NOTICE](NOTICE).
